package server

import (
	"bytes"
	"fmt"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/virtiofsd/go-virtiofsd/filesystem"
	"github.com/virtiofsd/go-virtiofsd/fuse"
	"github.com/virtiofsd/go-virtiofsd/logger"
)

type Server struct {
	fs      filesystem.FileSystem
	options atomic.Uint64
}

func New(fs filesystem.FileSystem) *Server { return &Server{fs: fs} }
func (s *Server) Destroy()                 { s.fs.Destroy() }

func (s *Server) HandleMessage(req []byte, resp []byte) (int, error) {
	if len(req) < fuse.InHeaderSize {
		return 0, fmt.Errorf("request too short")
	}
	// Use unsafe pointer to read InHeader directly - avoid binary.Read overhead
	h := *(*fuse.InHeader)(unsafe.Pointer(&req[0]))
	body := req[fuse.InHeaderSize:]
	op := fuse.Opcode(h.Opcode)
	ctx := filesystem.Context{UID: h.UID, GID: h.GID, Pid: int32(h.Pid)}
	if logger.IsDebugEnabled() {
		logger.Debugf("fuse: op=%s inode=%d unique=%d", op, h.Nodeid, h.Unique)
	}
	switch op {
	case fuse.OpInit:
		return s.doInit(h, body, resp)
	case fuse.OpDestroy:
		s.fs.Destroy()
		return 0, nil
	case fuse.OpLookup:
		return s.doLookup(ctx, h, body, resp)
	case fuse.OpForget:
		return s.doForget(ctx, h, body)
	case fuse.OpBatchForget:
		return s.doBatchForget(ctx, h, body)
	case fuse.OpGetattr:
		return s.doGetattr(ctx, h, body, resp)
	case fuse.OpSetattr:
		return s.doSetattr(ctx, h, body, resp)
	case fuse.OpReadlink:
		return s.doReadlink(ctx, h, resp)
	case fuse.OpSymlink:
		return s.doSymlink(ctx, h, body, resp)
	case fuse.OpMknod:
		return s.doMknod(ctx, h, body, resp)
	case fuse.OpMkdir:
		return s.doMkdir(ctx, h, body, resp)
	case fuse.OpUnlink:
		return s.doNameOp(ctx, h, body, resp, s.fs.Unlink)
	case fuse.OpRmdir:
		return s.doNameOp(ctx, h, body, resp, s.fs.Rmdir)
	case fuse.OpRename:
		return s.doRename(ctx, h, body, resp)
	case fuse.OpRename2:
		return s.doRename2(ctx, h, body, resp)
	case fuse.OpLink:
		return s.doLink(ctx, h, body, resp)
	case fuse.OpOpen:
		return s.doOpen(ctx, h, body, resp)
	case fuse.OpCreate:
		return s.doCreate(ctx, h, body, resp)
	case fuse.OpRead:
		return s.doRead(ctx, h, body, resp)
	case fuse.OpWrite:
		return s.doWrite(ctx, h, body, resp)
	case fuse.OpStatfs:
		return s.doStatfs(ctx, h, resp)
	case fuse.OpRelease:
		return s.doRelease(ctx, h, body, resp)
	case fuse.OpFsync:
		return s.doFsync(ctx, h, body, resp)
	case fuse.OpSetxattr:
		return s.doSetxattr(ctx, h, body, resp)
	case fuse.OpGetxattr:
		return s.doGetxattr(ctx, h, body, resp)
	case fuse.OpListxattr:
		return s.doListxattr(ctx, h, body, resp)
	case fuse.OpRemovexattr:
		return s.doRemovexattr(ctx, h, body, resp)
	case fuse.OpFlush:
		return s.doFlush(ctx, h, body, resp)
	case fuse.OpOpendir:
		return s.doOpendir(ctx, h, body, resp)
	case fuse.OpReaddir:
		return s.doReaddir(ctx, h, body, resp)
	case fuse.OpReaddirplus:
		return s.doReaddirplus(ctx, h, body, resp)
	case fuse.OpReleasedir:
		return s.doReleasedir(ctx, h, body, resp)
	case fuse.OpFsyncdir:
		return s.doFsyncdir(ctx, h, body, resp)
	case fuse.OpAccess:
		return s.doAccess(ctx, h, body, resp)
	case fuse.OpFallocate:
		return s.doFallocate(ctx, h, body, resp)
	case fuse.OpLseek:
		return s.doLseek(ctx, h, body, resp)
	case fuse.OpCopyFileRange:
		return s.doCopyFileRange(ctx, h, body, resp)
	case fuse.OpSyncfs:
		return s.doSyncfs(ctx, h, resp)
	case fuse.OpInterrupt:
		return 0, nil
	default:
		logger.Debugf("fuse: ENOSYS for op=%s (%d)", op, op)
		return replyError(syscall.ENOSYS, h.Unique, resp)
	}
}

func (s *Server) doInit(h fuse.InHeader, body, resp []byte) (int, error) {
	if len(body) < int(unsafe.Sizeof(fuse.InitIn{})) {
		return replyError(syscall.EINVAL, h.Unique, resp)
	}
	in := *(*fuse.InitIn)(unsafe.Pointer(&body[0]))
	if in.Major < fuse.KernelVersion {
		return replyError(syscall.EPROTO, h.Unique, resp)
	}
	if in.Major > fuse.KernelVersion {
		out := fuse.InitOut{Major: fuse.KernelVersion, Minor: fuse.KernelMinorVersion}
		return replyOk(h.Unique, &out, nil, resp)
	}
	if in.Minor < fuse.MinKernelMinorVersion {
		return replyError(syscall.EPROTO, h.Unique, resp)
	}
	supported := fuse.FuseAsyncRead | fuse.FuseParallelDirops | fuse.FuseBigWrites |
		fuse.FuseAutoInvalData | fuse.FuseAsyncDIO | fuse.FuseHasIoctlDir |
		fuse.FuseAtomicOTrunc | fuse.FuseMaxPages | fuse.FuseSubmounts |
		fuse.FuseInitExt | fuse.FuseCreateSuppGroup | fuse.FuseAllowIdmap
	capable := uint64(in.Flags)
	if capable&fuse.FuseInitExt != 0 {
		off := int(unsafe.Sizeof(in))
		if len(body) >= off+int(unsafe.Sizeof(fuse.InitInExt{})) {
			ext := *(*fuse.InitInExt)(unsafe.Pointer(&body[off]))
			capable |= uint64(ext.Flags2) << 32
		}
	}
	ps := uint32(syscall.Getpagesize())
	mp := (uint32(fuse.MaxBufferSize)-1)/ps + 1
	want, err := s.fs.Init(capable)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	en := capable & (want | supported)
	s.options.Store(en)
	out := fuse.InitOut{
		Major: fuse.KernelVersion, Minor: fuse.KernelMinorVersion,
		MaxReadahead: in.MaxReadahead, Flags: uint32(en),
		MaxBackground: 0xFFFF, CongestionThreshold: 0xFFFF / 4 * 3,
		MaxWrite: uint32(fuse.MaxBufferSize), TimeGran: 1,
		MaxPages: uint16(mp), Flags2: uint32(en >> 32),
	}
	return replyOk(h.Unique, &out, nil, resp)
}

// readStructUnsafe reads a struct directly from a byte slice using unsafe pointer.
// The caller must ensure data is large enough for the struct type.
// This is much faster than binary.Read as it avoids reflection.
func readStructUnsafe[T any](data []byte) T {
	return *(*T)(unsafe.Pointer(&data[0]))
}

func cstring(data []byte) string {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return string(data[:i])
	}
	return string(data)
}
