package vhost

import (
	"encoding/binary"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/unix"

	vhost_user "github.com/example/go-vhost/vhost/vhost_user"
	"github.com/virtiofsd/go-virtiofsd/fuse"
	"github.com/virtiofsd/go-virtiofsd/logger"
	"github.com/virtiofsd/go-virtiofsd/server"
)

// Buffer pools to reduce memory allocation overhead
var (
	// Pool for FUSE response buffers (1MB + header)
	responseBufferPool = sync.Pool{
		New: func() interface{} {
			buf := make([]byte, fuse.MaxBufferSize+fuse.FuseBufferHeaderSize)
			return &buf
		},
	}
)

const (
	// MaxTagLen is the maximum length of the virtio-fs tag
	MaxTagLen = 36
	// Number of request queues (excluding hiprio queue)
	RequestQueues = 1
	// NumQueues is the total number of queues
	NumQueues = 2
)

// VirtioFsConfig represents the virtio-fs device configuration
type VirtioFsConfig struct {
	Tag              [MaxTagLen]byte
	NumRequestQueues uint32
}

// Backend implements the vhost-user backend for virtio-fs using go-vhost library.
type Backend struct {
	srv      *server.Server
	listener *vhost_user.Listener
	handler  *vhost_user.BackendReqHandler
	mu       sync.Mutex
	quit     chan struct{}
	tag      string

	// Vhost-user state
	features            uint64
	ackedFeatures       uint64
	protocolFeatures    vhost_user.VhostUserProtocolFeatures
	memoryRegions       []vhost_user.VhostUserMemoryRegion
	memoryFiles         []*os.File
	mappedRegions       []*MappedRegion
	vrings              [NumQueues]*VringInfo
	backendRequestor    *vhost_user.Backend
}

// VringInfo contains information about a single vring
type VringInfo struct {
	Num       uint32
	Addr      *vhost_user.VhostUserVringAddr
	Base      uint32
	KickFd    *os.File
	CallFd    *os.File
	ErrFd     *os.File
	Enabled   bool
	
	// Runtime state
	lastAvailIdx uint16
	stopCh       chan struct{}
	
	// Cached translated addresses (set once in SetVringAddr, avoid per-request translation)
	cachedDescAddr  uintptr
	cachedAvailAddr uintptr
	cachedUsedAddr  uintptr
	addrCached      bool
}

// MappedRegion represents a memory-mapped region
type MappedRegion struct {
	GuestPhysAddr uint64
	Size          uint64
	UserAddr      uint64
	MmapOffset    uint64
	MmapAddr      uintptr // The mmap'd address in our process
}

// Virtqueue descriptor
type VringDesc struct {
	Addr  uint64
	Len   uint32
	Flags uint16
	Next  uint16
}

const (
	VringDescFNext     uint16 = 1
	VringDescFWrite    uint16 = 2
	VringDescFIndirect uint16 = 4
)

// Available ring entry
type VringAvail struct {
	Flags uint16
	Idx   uint16
	// Ring entries follow
}

// Used ring entry  
type VringUsedElem struct {
	Id  uint32
	Len uint32
}

type VringUsed struct {
	Flags uint16
	Idx   uint16
	// Ring entries follow
}

// NewBackend creates a new vhost-user backend using go-vhost library.
func NewBackend(srv *server.Server, socketPath string, tag string) (*Backend, error) {
	listener, err := vhost_user.NewListener(socketPath, true)
	if err != nil {
		return nil, fmt.Errorf("failed to create listener: %w", err)
	}

	b := &Backend{
		srv:      srv,
		listener: listener,
		quit:     make(chan struct{}),
		tag:      tag,
	}

	// Initialize vrings
	for i := range b.vrings {
		b.vrings[i] = &VringInfo{}
	}

	return b, nil
}

// Run accepts a single connection and processes vhost-user messages.
func (b *Backend) Run() error {
	logger.Infof("vhost-user: waiting for connection")

	conn, err := b.listener.Accept()
	if err != nil {
		return fmt.Errorf("failed to accept connection: %w", err)
	}
	if conn == nil {
		return fmt.Errorf("no connection accepted")
	}

	logger.Infof("vhost-user: connected")

	// Create the backend request handler using go-vhost
	b.handler, err = vhost_user.BackendReqHandlerFromStream(conn, b)
	if err != nil {
		conn.Close()
		return fmt.Errorf("failed to create handler: %w", err)
	}

	// Process messages until quit or error
	for {
		select {
		case <-b.quit:
			return nil
		default:
		}

		if err := b.handler.HandleRequest(); err != nil {
			// Check if it's a disconnect
			if vhostErr, ok := err.(*vhost_user.Error); ok {
				if vhostErr.Kind == vhost_user.ErrDisconnected {
					logger.Infof("vhost-user: frontend disconnected")
					return nil
				}
			}
			logger.Errorf("vhost-user: handle request error: %v", err)
			return fmt.Errorf("handle request error: %w", err)
		}
	}
}

// Stop signals the backend to stop.
func (b *Backend) Stop() {
	close(b.quit)
	if b.backendRequestor != nil {
		b.backendRequestor.Close()
	}
	b.closeAllVringFds()
	b.closeMemoryFiles()
	if b.listener != nil {
		b.listener.Close()
	}
	b.srv.Destroy()
}

func (b *Backend) closeAllVringFds() {
	for _, vr := range b.vrings {
		if vr != nil {
			if vr.KickFd != nil {
				vr.KickFd.Close()
			}
			if vr.CallFd != nil {
				vr.CallFd.Close()
			}
			if vr.ErrFd != nil {
				vr.ErrFd.Close()
			}
		}
	}
}

func (b *Backend) closeMemoryFiles() {
	b.unmapMemory()
	for _, f := range b.memoryFiles {
		if f != nil {
			f.Close()
		}
	}
	b.memoryFiles = nil
}

// ==================== VhostUserBackendReqHandler Interface Implementation ====================

// SetOwner implements VhostUserBackendReqHandler
func (b *Backend) SetOwner() error {
	logger.Debugf("vhost-user: SET_OWNER")
	return nil
}

// ResetOwner implements VhostUserBackendReqHandler
func (b *Backend) ResetOwner() error {
	logger.Debugf("vhost-user: RESET_OWNER")
	return nil
}

// ResetDevice implements VhostUserBackendReqHandler
func (b *Backend) ResetDevice() error {
	logger.Debugf("vhost-user: RESET_DEVICE")
	b.closeAllVringFds()
	for i := range b.vrings {
		b.vrings[i] = &VringInfo{}
	}
	return nil
}

// GetFeatures implements VhostUserBackendReqHandler
func (b *Backend) GetFeatures() (uint64, error) {
	// Required virtio features for virtio-fs
	features := uint64(1<<32) | // VIRTIO_F_VERSION_1
		uint64(1<<28) | // VIRTIO_RING_F_INDIRECT_DESC
		uint64(1<<29) | // VIRTIO_RING_F_EVENT_IDX - enables notification suppression
		uint64(vhost_user.VhostUserVirtioFeaturesProtocolFeatures) // VHOST_USER_F_PROTOCOL_FEATURES
	
	b.features = features
	logger.Debugf("vhost-user: GET_FEATURES -> 0x%x", features)
	return features, nil
}

// SetFeatures implements VhostUserBackendReqHandler
func (b *Backend) SetFeatures(features uint64) error {
	b.ackedFeatures = features
	logger.Debugf("vhost-user: SET_FEATURES = 0x%x (EVENT_IDX=%v)", features, features&(1<<29) != 0)
	return nil
}

// SetMemTable implements VhostUserBackendReqHandler
func (b *Backend) SetMemTable(regions []vhost_user.VhostUserMemoryRegion, files []*os.File) error {
	logger.Debugf("vhost-user: SET_MEM_TABLE with %d regions, %d files", len(regions), len(files))
	
	// Unmap and close old regions
	b.unmapMemory()
	b.closeMemoryFiles()
	
	b.memoryRegions = regions
	b.memoryFiles = files
	b.mappedRegions = make([]*MappedRegion, len(regions))
	
	// Map each region
	for i, region := range regions {
		if i >= len(files) || files[i] == nil {
			return fmt.Errorf("missing file for region %d", i)
		}
		
		logger.Debugf("vhost-user: mapping region %d: guest_phys=0x%x size=0x%x user_addr=0x%x mmap_offset=0x%x",
			i, region.GuestPhysAddr, region.MemorySize, region.UserAddr, region.MmapOffset)
		
		// mmap the shared memory region
		data, err := unix.Mmap(int(files[i].Fd()), int64(region.MmapOffset), int(region.MemorySize),
			unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
		if err != nil {
			return fmt.Errorf("failed to mmap region %d: %w", i, err)
		}
		
		b.mappedRegions[i] = &MappedRegion{
			GuestPhysAddr: region.GuestPhysAddr,
			Size:          region.MemorySize,
			UserAddr:      region.UserAddr,
			MmapOffset:    region.MmapOffset,
			MmapAddr:      uintptr(unsafe.Pointer(&data[0])),
		}
		
		logger.Debugf("vhost-user: mapped region %d at %p", i, unsafe.Pointer(b.mappedRegions[i].MmapAddr))
	}
	
	return nil
}

// unmapMemory unmaps all memory regions
func (b *Backend) unmapMemory() {
	for i, region := range b.mappedRegions {
		if region != nil && region.MmapAddr != 0 {
			data := unsafe.Slice((*byte)(unsafe.Pointer(region.MmapAddr)), region.Size)
			unix.Munmap(data)
			b.mappedRegions[i] = nil
		}
	}
	b.mappedRegions = nil
}

// translateAddr translates a guest address to host address.
// It tries UserAddr first (used for vring addresses), then GuestPhysAddr (used for buffer addresses).
func (b *Backend) translateAddr(guestAddr uint64, size uint64) (uintptr, error) {
	// First try UserAddr (QEMU user-space address) - used for vring desc/avail/used
	for _, region := range b.mappedRegions {
		if region == nil {
			continue
		}
		if guestAddr >= region.UserAddr && guestAddr+size <= region.UserAddr+region.Size {
			offset := guestAddr - region.UserAddr
			return region.MmapAddr + uintptr(offset), nil
		}
	}
	
	// Then try GuestPhysAddr (guest physical address) - used for buffer addresses in descriptors
	for _, region := range b.mappedRegions {
		if region == nil {
			continue
		}
		if guestAddr >= region.GuestPhysAddr && guestAddr+size <= region.GuestPhysAddr+region.Size {
			offset := guestAddr - region.GuestPhysAddr
			return region.MmapAddr + uintptr(offset), nil
		}
	}
	
	// Debug output on failure (only if debug enabled)
	if logger.IsDebugEnabled() {
		for i, region := range b.mappedRegions {
			if region != nil {
				logger.Debugf("translateAddr: addr=0x%x region[%d]: UserAddr=0x%x-0x%x GuestPhys=0x%x-0x%x",
					guestAddr, i, region.UserAddr, region.UserAddr+region.Size,
					region.GuestPhysAddr, region.GuestPhysAddr+region.Size)
			}
		}
	}
	return 0, fmt.Errorf("address 0x%x not found in any mapped region", guestAddr)
}

// SetVringNum implements VhostUserBackendReqHandler
func (b *Backend) SetVringNum(index uint32, num uint32) error {
	logger.Debugf("vhost-user: SET_VRING_NUM index=%d num=%d", index, num)
	if index >= NumQueues {
		return fmt.Errorf("invalid vring index: %d", index)
	}
	b.vrings[index].Num = num
	return nil
}

// SetVringAddr implements VhostUserBackendReqHandler
func (b *Backend) SetVringAddr(index uint32, flags vhost_user.VhostUserVringAddrFlags, descriptor, used, available, logAddr uint64) error {
	logger.Debugf("vhost-user: SET_VRING_ADDR index=%d desc=0x%x avail=0x%x used=0x%x", index, descriptor, available, used)
	if index >= NumQueues {
		return fmt.Errorf("invalid vring index: %d", index)
	}
	b.vrings[index].Addr = &vhost_user.VhostUserVringAddr{
		Index:      index,
		Flags:      uint32(flags),
		Descriptor: descriptor,
		Used:       used,
		Available:  available,
		Log:        logAddr,
	}
	
	// Try to cache translated addresses immediately (memory regions should already be set)
	b.cacheVringAddrs(index)
	
	return nil
}

// cacheVringAddrs translates and caches vring addresses for the given index.
func (b *Backend) cacheVringAddrs(index uint32) {
	vring := b.vrings[index]
	if vring.Addr == nil || len(b.mappedRegions) == 0 {
		return
	}
	
	descAddr, err := b.translateAddr(vring.Addr.Descriptor, 0)
	if err != nil {
		return
	}
	availAddr, err := b.translateAddr(vring.Addr.Available, 0)
	if err != nil {
		return
	}
	usedAddr, err := b.translateAddr(vring.Addr.Used, 0)
	if err != nil {
		return
	}
	
	vring.cachedDescAddr = descAddr
	vring.cachedAvailAddr = availAddr
	vring.cachedUsedAddr = usedAddr
	vring.addrCached = true
	logger.Debugf("vhost-user: cached vring %d addresses: desc=0x%x avail=0x%x used=0x%x", index, descAddr, availAddr, usedAddr)
}

// SetVringBase implements VhostUserBackendReqHandler
func (b *Backend) SetVringBase(index uint32, base uint32) error {
	logger.Debugf("vhost-user: SET_VRING_BASE index=%d base=%d", index, base)
	if index >= NumQueues {
		return fmt.Errorf("invalid vring index: %d", index)
	}
	b.vrings[index].Base = base
	return nil
}

// GetVringBase implements VhostUserBackendReqHandler
func (b *Backend) GetVringBase(index uint32) (*vhost_user.VhostUserVringState, error) {
	logger.Debugf("vhost-user: GET_VRING_BASE index=%d", index)
	if index >= NumQueues {
		return nil, fmt.Errorf("invalid vring index: %d", index)
	}
	return &vhost_user.VhostUserVringState{
		Index: index,
		Num:   b.vrings[index].Base,
	}, nil
}

// SetVringKick implements VhostUserBackendReqHandler
func (b *Backend) SetVringKick(index uint8, fd *os.File) error {
	logger.Debugf("vhost-user: SET_VRING_KICK index=%d", index)
	if int(index) >= NumQueues {
		if fd != nil {
			fd.Close()
		}
		return fmt.Errorf("invalid vring index: %d", index)
	}
	if b.vrings[index].KickFd != nil {
		b.vrings[index].KickFd.Close()
	}
	b.vrings[index].KickFd = fd
	return nil
}

// SetVringCall implements VhostUserBackendReqHandler
func (b *Backend) SetVringCall(index uint8, fd *os.File) error {
	if fd != nil {
		logger.Debugf("vhost-user: SET_VRING_CALL index=%d fd=%d (name=%s)", index, fd.Fd(), fd.Name())
	} else {
		logger.Debugf("vhost-user: SET_VRING_CALL index=%d fd=nil (polling mode)", index)
	}
	if int(index) >= NumQueues {
		if fd != nil {
			fd.Close()
		}
		return fmt.Errorf("invalid vring index: %d", index)
	}
	if b.vrings[index].CallFd != nil {
		b.vrings[index].CallFd.Close()
	}
	b.vrings[index].CallFd = fd
	return nil
}

// SetVringErr implements VhostUserBackendReqHandler
func (b *Backend) SetVringErr(index uint8, fd *os.File) error {
	logger.Debugf("vhost-user: SET_VRING_ERR index=%d", index)
	if int(index) >= NumQueues {
		if fd != nil {
			fd.Close()
		}
		return fmt.Errorf("invalid vring index: %d", index)
	}
	if b.vrings[index].ErrFd != nil {
		b.vrings[index].ErrFd.Close()
	}
	b.vrings[index].ErrFd = fd
	return nil
}

// GetProtocolFeatures implements VhostUserBackendReqHandler
func (b *Backend) GetProtocolFeatures() (vhost_user.VhostUserProtocolFeatures, error) {
	features := vhost_user.VhostUserProtocolFeaturesMQ |         // MQ support
		vhost_user.VhostUserProtocolFeaturesReplyAck |           // Reply acknowledgment
		vhost_user.VhostUserProtocolFeaturesBackendReq |         // Backend requests
		vhost_user.VhostUserProtocolFeaturesBackendSendFd |      // Backend can send FDs
		vhost_user.VhostUserProtocolFeaturesConfigureMemSlots   // Configure memory slots
	
	if b.tag != "" {
		features |= vhost_user.VhostUserProtocolFeaturesConfig   // Config space support
	}
	
	logger.Debugf("vhost-user: GET_PROTOCOL_FEATURES -> 0x%x", features)
	return features, nil
}

// SetProtocolFeatures implements VhostUserBackendReqHandler
func (b *Backend) SetProtocolFeatures(features uint64) error {
	b.protocolFeatures = vhost_user.VhostUserProtocolFeatures(features)
	logger.Debugf("vhost-user: SET_PROTOCOL_FEATURES = 0x%x", features)
	return nil
}

// GetQueueNum implements VhostUserBackendReqHandler
func (b *Backend) GetQueueNum() (uint64, error) {
	logger.Debugf("vhost-user: GET_QUEUE_NUM -> %d", NumQueues)
	return NumQueues, nil
}

// SetVringEnable implements VhostUserBackendReqHandler
func (b *Backend) SetVringEnable(index uint32, enable bool) error {
	logger.Debugf("vhost-user: SET_VRING_ENABLE index=%d enable=%v", index, enable)
	if index >= NumQueues {
		return fmt.Errorf("invalid vring index: %d", index)
	}
	
	vring := b.vrings[index]
	wasEnabled := vring.Enabled
	vring.Enabled = enable
	
	if enable && !wasEnabled {
		// Start the vring processing goroutine
		if vring.KickFd == nil {
			return fmt.Errorf("kick fd not set for vring %d", index)
		}
		vring.stopCh = make(chan struct{})
		go b.handleEvent(index)
		logger.Infof("vhost-user: started vring %d processing", index)
	} else if !enable && wasEnabled {
		// Stop the vring processing goroutine
		if vring.stopCh != nil {
			close(vring.stopCh)
			vring.stopCh = nil
		}
		logger.Infof("vhost-user: stopped vring %d processing", index)
	}
	
	return nil
}

// GetConfig implements VhostUserBackendReqHandler
func (b *Backend) GetConfig(offset uint32, size uint32, flags vhost_user.VhostUserConfigFlags) ([]byte, error) {
	logger.Debugf("vhost-user: GET_CONFIG offset=%d size=%d", offset, size)
	
	// Build VirtioFsConfig: tag[36] + num_request_queues(Le32)
	config := make([]byte, MaxTagLen+4)
	// Copy tag (UTF-8, NUL padded)
	copy(config[0:MaxTagLen], []byte(b.tag))
	// num_request_queues = 1
	binary.LittleEndian.PutUint32(config[MaxTagLen:], RequestQueues)
	
	// Extract the requested portion
	if offset >= uint32(len(config)) {
		offset = 0
	}
	end := offset + size
	if end > uint32(len(config)) {
		end = uint32(len(config))
	}
	
	return config[offset:end], nil
}

// SetConfig implements VhostUserBackendReqHandler
func (b *Backend) SetConfig(offset uint32, buf []byte, flags vhost_user.VhostUserConfigFlags) error {
	logger.Debugf("vhost-user: SET_CONFIG offset=%d size=%d", offset, len(buf))
	// virtio-fs config is read-only, so we just ignore this
	return nil
}

// SetBackendReqFd implements VhostUserBackendReqHandler
func (b *Backend) SetBackendReqFd(backend *vhost_user.Backend) error {
	logger.Debugf("vhost-user: SET_BACKEND_REQ_FD")
	if b.backendRequestor != nil {
		b.backendRequestor.Close()
	}
	b.backendRequestor = backend
	return nil
}

// GetInflightFd implements VhostUserBackendReqHandler
func (b *Backend) GetInflightFd(inflight *vhost_user.VhostUserInflight) (*vhost_user.VhostUserInflight, *os.File, error) {
	logger.Debugf("vhost-user: GET_INFLIGHT_FD")
	// Not supported for now
	return nil, nil, fmt.Errorf("inflight fd not supported")
}

// SetInflightFd implements VhostUserBackendReqHandler
func (b *Backend) SetInflightFd(inflight *vhost_user.VhostUserInflight, file *os.File) error {
	logger.Debugf("vhost-user: SET_INFLIGHT_FD")
	if file != nil {
		file.Close()
	}
	// Not supported for now
	return nil
}

// GetMaxMemSlots implements VhostUserBackendReqHandler
func (b *Backend) GetMaxMemSlots() (uint64, error) {
	logger.Debugf("vhost-user: GET_MAX_MEM_SLOTS -> 32")
	return 32, nil
}

// AddMemRegion implements VhostUserBackendReqHandler
func (b *Backend) AddMemRegion(region *vhost_user.VhostUserSingleMemoryRegion, fd *os.File) error {
	logger.Debugf("vhost-user: ADD_MEM_REG guest_phys=0x%x size=0x%x user_addr=0x%x mmap_offset=0x%x",
		region.Region.GuestPhysAddr, region.Region.MemorySize, region.Region.UserAddr, region.Region.MmapOffset)
	
	if fd == nil {
		return fmt.Errorf("missing file for memory region")
	}
	
	// mmap the shared memory region
	data, err := unix.Mmap(int(fd.Fd()), int64(region.Region.MmapOffset), int(region.Region.MemorySize),
		unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		fd.Close()
		return fmt.Errorf("failed to mmap region: %w", err)
	}
	
	mappedRegion := &MappedRegion{
		GuestPhysAddr: region.Region.GuestPhysAddr,
		Size:          region.Region.MemorySize,
		UserAddr:      region.Region.UserAddr,
		MmapOffset:    region.Region.MmapOffset,
		MmapAddr:      uintptr(unsafe.Pointer(&data[0])),
	}
	
	b.memoryRegions = append(b.memoryRegions, region.Region)
	b.memoryFiles = append(b.memoryFiles, fd)
	b.mappedRegions = append(b.mappedRegions, mappedRegion)
	
	logger.Debugf("vhost-user: mapped region at %p, UserAddr range: 0x%x-0x%x", 
		unsafe.Pointer(mappedRegion.MmapAddr), mappedRegion.UserAddr, mappedRegion.UserAddr+mappedRegion.Size)
	
	return nil
}

// RemoveMemRegion implements VhostUserBackendReqHandler
func (b *Backend) RemoveMemRegion(region *vhost_user.VhostUserSingleMemoryRegion) error {
	logger.Debugf("vhost-user: REM_MEM_REG user_addr=0x%x", region.Region.UserAddr)
	// Find and remove the region
	for i, r := range b.memoryRegions {
		if r.GuestPhysAddr == region.Region.GuestPhysAddr &&
			r.MemorySize == region.Region.MemorySize {
			// Unmap the region
			if i < len(b.mappedRegions) && b.mappedRegions[i] != nil {
				mapped := b.mappedRegions[i]
				if mapped.MmapAddr != 0 {
					data := unsafe.Slice((*byte)(unsafe.Pointer(mapped.MmapAddr)), mapped.Size)
					unix.Munmap(data)
				}
				b.mappedRegions = append(b.mappedRegions[:i], b.mappedRegions[i+1:]...)
			}
			// Close the file
			if i < len(b.memoryFiles) && b.memoryFiles[i] != nil {
				b.memoryFiles[i].Close()
				b.memoryFiles = append(b.memoryFiles[:i], b.memoryFiles[i+1:]...)
			}
			// Remove from regions
			b.memoryRegions = append(b.memoryRegions[:i], b.memoryRegions[i+1:]...)
			break
		}
	}
	return nil
}

// SetDeviceStateFd implements VhostUserBackendReqHandler
func (b *Backend) SetDeviceStateFd(direction vhost_user.VhostTransferStateDirection, phase vhost_user.VhostTransferStatePhase, fd *os.File) (*os.File, error) {
	logger.Debugf("vhost-user: SET_DEVICE_STATE_FD direction=%d phase=%d", direction, phase)
	if fd != nil {
		fd.Close()
	}
	// Not supported for migration
	return nil, fmt.Errorf("device state transfer not supported")
}

// CheckDeviceState implements VhostUserBackendReqHandler
func (b *Backend) CheckDeviceState() error {
	logger.Debugf("vhost-user: CHECK_DEVICE_STATE")
	return nil
}

// GetShmemConfig implements VhostUserBackendReqHandler
func (b *Backend) GetShmemConfig() (*vhost_user.VhostUserShMemConfig, error) {
	logger.Debugf("vhost-user: GET_SHMEM_CONFIG")
	// virtio-fs uses a single shared memory region with DAX window
	return &vhost_user.VhostUserShMemConfig{
		NRegions: 1,
		Padding:  0,
	}, nil
}

// SetLogBase implements VhostUserBackendReqHandler
func (b *Backend) SetLogBase(logInfo *vhost_user.VhostUserLog, file *os.File) error {
	logger.Debugf("vhost-user: SET_LOG_BASE")
	if file != nil {
		file.Close()
	}
	// Logging not implemented
	return nil
}

// GetSharedObject implements VhostUserBackendReqHandler
func (b *Backend) GetSharedObject(uuid vhost_user.VhostUserSharedMsg) (*os.File, error) {
	logger.Debugf("vhost-user: GET_SHARED_OBJECT")
	return nil, fmt.Errorf("shared object not supported")
}

// ==================== Vring Processing (similar to Rust virtiofsd) ====================

// handleEvent processes events from a virtqueue using serial processing.
// Virtio-fs guest requests are almost always sequentially dependent (lookup → getattr
// → open → read), so real concurrency is near zero. Serial processing avoids all
// channel/goroutine overhead and achieves the lowest latency per request.
func (b *Backend) handleEvent(index uint32) {
	vring := b.vrings[index]
	kickFd := int(vring.KickFd.Fd())
	
	logger.Infof("vhost-user: vring %d processor started (serial), kickFd=%d", index, kickFd)
	
	// Create epoll instance
	epfd, err := unix.EpollCreate1(0)
	if err != nil {
		logger.Errorf("vhost-user: failed to create epoll: %v", err)
		return
	}
	defer unix.Close(epfd)
	
	// Add kick fd to epoll
	event := unix.EpollEvent{Events: unix.EPOLLIN, Fd: int32(kickFd)}
	if err := unix.EpollCtl(epfd, unix.EPOLL_CTL_ADD, kickFd, &event); err != nil {
		logger.Errorf("vhost-user: failed to add kick fd to epoll: %v", err)
		return
	}

	events := make([]unix.EpollEvent, 1)
	
	for {
		select {
		case <-vring.stopCh:
			logger.Infof("vhost-user: vring %d processor stopping", index)
			return
		case <-b.quit:
			logger.Infof("vhost-user: vring %d processor stopping (backend quit)", index)
			return
		default:
		}
		
		// Wait for kick event with timeout
		n, err := unix.EpollWait(epfd, events, 100) // 100ms timeout
		if err != nil {
			if err == unix.EINTR {
				continue
			}
			logger.Errorf("vhost-user: epoll wait error: %v", err)
			return
		}
		
		if n == 0 {
			// Timeout: still try processing in case we missed a kick.
			if err := b.processQueue(index); err != nil {
				logger.Errorf("vhost-user: error processing vring %d (timeout poll): %v", index, err)
			}
			continue
		}
		
		// Read the eventfd to clear it
		var buf [8]byte
		unix.Read(kickFd, buf[:])
		
		// Process available descriptors serially
		if err := b.processQueue(index); err != nil {
			logger.Errorf("vhost-user: error processing vring %d: %v", index, err)
		}
	}
}

// processQueue processes all available descriptors serially with minimal overhead.
func (b *Backend) processQueue(index uint32) error {
	vring := b.vrings[index]
	if vring.Addr == nil {
		return fmt.Errorf("vring address not set")
	}
	if !vring.addrCached {
		b.cacheVringAddrs(index)
		if !vring.addrCached {
			return fmt.Errorf("failed to cache vring addresses")
		}
	}

	descAddr := vring.cachedDescAddr
	availAddr := vring.cachedAvailAddr
	usedAddr := vring.cachedUsedAddr
	queueSize := vring.Num
	eventIdxEnabled := b.ackedFeatures&(1<<29) != 0

	usedRingIdx := (*VringUsed)(unsafe.Pointer(usedAddr)).Idx
	startUsedRingIdx := usedRingIdx

	for {
		availFlagsAndIdx := atomic.LoadUint32((*uint32)(unsafe.Pointer(availAddr)))
		availIdx := uint16(availFlagsAndIdx >> 16)

		if vring.lastAvailIdx == availIdx {
			break
		}

		for vring.lastAvailIdx != availIdx {
			ringIdx := vring.lastAvailIdx % uint16(queueSize)
			availRingOffset := unsafe.Sizeof(VringAvail{}) + uintptr(ringIdx)*2
			descIdx := *(*uint16)(unsafe.Pointer(availAddr + availRingOffset))

			usedLen, err := b.handleRequest(descAddr, descIdx, queueSize)
			if err != nil {
				logger.Errorf("vhost-user: error processing descriptor chain: %v", err)
				usedLen = 0
			}

			usedElemOffset := unsafe.Sizeof(VringUsed{}) + uintptr(usedRingIdx%uint16(queueSize))*unsafe.Sizeof(VringUsedElem{})
			usedElem := (*VringUsedElem)(unsafe.Pointer(usedAddr + usedElemOffset))
			usedElem.Id = uint32(descIdx)
			usedElem.Len = usedLen
			usedRingIdx++
			vring.lastAvailIdx++
		}

		if eventIdxEnabled {
			availEventOffset := unsafe.Sizeof(VringUsed{}) + uintptr(queueSize)*unsafe.Sizeof(VringUsedElem{})
			availEventPtr := (*uint16)(unsafe.Pointer(usedAddr + availEventOffset))
			*availEventPtr = availIdx
			var fence uint32
			atomic.StoreUint32(&fence, 0)
			newAvailFlagsAndIdx := atomic.LoadUint32((*uint32)(unsafe.Pointer(availAddr)))
			newAvailIdx := uint16(newAvailFlagsAndIdx >> 16)
			if newAvailIdx != availIdx {
				continue
			}
		}
		break
	}

	if usedRingIdx == startUsedRingIdx {
		return nil
	}

	var fence uint32
	atomic.StoreUint32(&fence, 0)
	usedIdxPtr := (*uint16)(unsafe.Pointer(usedAddr + unsafe.Offsetof(VringUsed{}.Idx)))
	*usedIdxPtr = usedRingIdx

	if vring.CallFd != nil {
		var val [8]byte
		binary.LittleEndian.PutUint64(val[:], 1)
		unix.Write(int(vring.CallFd.Fd()), val[:])
	}

	return nil
}

// vringNeedEvent checks if a notification should be sent (EVENT_IDX logic).
// Returns true if the event index is between old and new (wrapping considered).
func vringNeedEvent(eventIdx, newIdx, oldIdx uint16) bool {
	return (newIdx - eventIdx - 1) < (newIdx - oldIdx)
}

// handleRequest processes a single descriptor chain (FUSE request)
func (b *Backend) handleRequest(descAddr uintptr, headIdx uint16, queueSize uint32) (uint32, error) {
	// Use stack-allocated arrays for the common case (1-4 buffers per chain).
	// This avoids heap allocation for the typical virtio-fs descriptor chain.
	var readBufStack [4][]byte
	var writeBufStack [4][]byte
	readBufs := readBufStack[:0]
	writeBufs := writeBufStack[:0]
	
	// Process descriptor chain, handling indirect descriptors
	currentDescAddr := descAddr
	currentQueueSize := queueSize
	descIdx := headIdx
	
	for {
		if uint32(descIdx) >= currentQueueSize {
			return 0, fmt.Errorf("descriptor index %d out of range (queueSize=%d)", descIdx, currentQueueSize)
		}
		
		desc := (*VringDesc)(unsafe.Pointer(currentDescAddr + uintptr(descIdx)*unsafe.Sizeof(VringDesc{})))
		
		// Check for indirect descriptor
		if desc.Flags&VringDescFIndirect != 0 {
			// This is an indirect descriptor - the buffer contains a descriptor table
			indirectAddr, err := b.translateAddr(desc.Addr, uint64(desc.Len))
			if err != nil {
				return 0, fmt.Errorf("failed to translate indirect descriptor addr: %w", err)
			}
			
			// Number of descriptors in the indirect table
			indirectCount := desc.Len / uint32(unsafe.Sizeof(VringDesc{}))
			
			// Switch to processing the indirect table
			currentDescAddr = indirectAddr
			currentQueueSize = indirectCount
			descIdx = 0
			continue
		}
		
		bufAddr, err := b.translateAddr(desc.Addr, uint64(desc.Len))
		if err != nil {
			return 0, fmt.Errorf("failed to translate buffer addr: %w", err)
		}
		
		buf := unsafe.Slice((*byte)(unsafe.Pointer(bufAddr)), desc.Len)
		
		if desc.Flags&VringDescFWrite != 0 {
			// Writable buffer (for response)
			writeBufs = append(writeBufs, buf)
		} else {
			// Readable buffer (request data)
			readBufs = append(readBufs, buf)
		}
		
		if desc.Flags&VringDescFNext == 0 {
			break
		}
		descIdx = desc.Next
	}
	
	// Combine read buffers into a single request
	// Optimization: if there's only one buffer, use it directly without copying
	var request []byte
	if len(readBufs) == 1 {
		request = readBufs[0]
	} else {
		var totalReadLen int
		for _, buf := range readBufs {
			totalReadLen += len(buf)
		}
		request = make([]byte, totalReadLen)
		offset := 0
		for _, buf := range readBufs {
			copy(request[offset:], buf)
			offset += len(buf)
		}
	}
	
	if len(request) < 40 { // Minimum FUSE header size
		return 0, fmt.Errorf("request too small: %d bytes", len(request))
	}

	// Optimization: if there's only one write buffer and it's large enough,
	// use it directly as the response buffer to avoid an extra copy.
	var response []byte
	var responseBufPtr *[]byte
	useDirectWrite := false

	if len(writeBufs) == 1 && len(writeBufs[0]) >= fuse.MaxBufferSize+fuse.FuseBufferHeaderSize {
		// Use the single write buffer directly
		response = writeBufs[0]
		useDirectWrite = true
	} else {
		// Use pooled buffer
		responseBufPtr = responseBufferPool.Get().(*[]byte)
		response = *responseBufPtr
	}

	respLen, err := b.srv.HandleMessage(request, response)
	if err != nil {
		if responseBufPtr != nil {
			responseBufferPool.Put(responseBufPtr)
		}
		logger.Errorf("vhost-user: FUSE error: %v", err)
		return 0, err
	}
	
	// Copy response to write buffers (only if not using direct write)
	if !useDirectWrite && respLen > 0 && len(writeBufs) > 0 {
		respOffset := 0
		for _, buf := range writeBufs {
			toCopy := respLen - respOffset
			if toCopy > len(buf) {
				toCopy = len(buf)
			}
			if toCopy > 0 {
				copy(buf, response[respOffset:respOffset+toCopy])
				respOffset += toCopy
			}
			if respOffset >= respLen {
				break
			}
		}
	}

	// Return pooled buffer if we used it
	if responseBufPtr != nil {
		responseBufferPool.Put(responseBufPtr)
	}
	
	return uint32(respLen), nil
}
