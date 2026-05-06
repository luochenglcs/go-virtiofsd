// Package main demonstrates how to use the go-virtiofsd framework
// by implementing a simple in-memory filesystem (MemFS).
//
// Usage:
//
//	go run ./example/memfs -socket /tmp/virtiofsd.sock
//
// Then start a VM with virtio-fs device pointing to the socket.
package main

import (
	"flag"
	"log"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	virtiofsd "github.com/virtiofsd/go-virtiofsd"
	"github.com/virtiofsd/go-virtiofsd/filesystem"
	"github.com/virtiofsd/go-virtiofsd/fuse"
)

// inode represents a file or directory in the in-memory filesystem.
type inode struct {
	id       uint64
	name     string
	mode     uint32
	uid      uint32
	gid      uint32
	size     uint64
	nlink    uint32
	atime    time.Time
	mtime    time.Time
	ctime    time.Time
	data     []byte            // file content
	children map[string]uint64 // directory entries: name -> inode id
	parent   uint64
	xattrs   map[string][]byte
}

// MemFS implements filesystem.FileSystem with an in-memory filesystem.
// It supports basic operations: lookup, getattr, mkdir, create, read, write,
// readdir, unlink, rmdir, symlink, link, rename, etc.
type MemFS struct {
	filesystem.DefaultFileSystem

	mu      sync.RWMutex
	inodes  map[uint64]*inode
	nextID  atomic.Uint64
	lookups map[uint64]uint64 // inode -> lookup count
}

// NewMemFS creates a new in-memory filesystem with a root directory.
func NewMemFS() *MemFS {
	now := time.Now()
	root := &inode{
		id:       fuse.RootID,
		name:     "",
		mode:     syscall.S_IFDIR | 0755,
		uid:      0,
		gid:      0,
		nlink:    2,
		atime:    now,
		mtime:    now,
		ctime:    now,
		children: make(map[string]uint64),
		xattrs:   make(map[string][]byte),
	}
	fs := &MemFS{
		inodes:  map[uint64]*inode{fuse.RootID: root},
		lookups: make(map[uint64]uint64),
	}
	fs.nextID.Store(2)
	return fs
}

func (fs *MemFS) allocID() uint64 {
	return fs.nextID.Add(1)
}

func (fs *MemFS) inodeToAttr(n *inode) fuse.Attr {
	return fuse.Attr{
		Ino:       n.id,
		Size:      n.size,
		Blocks:    (n.size + 511) / 512,
		Atime:     uint64(n.atime.Unix()),
		Mtime:     uint64(n.mtime.Unix()),
		Ctime:     uint64(n.ctime.Unix()),
		AtimeNsec: uint32(n.atime.Nanosecond()),
		MtimeNsec: uint32(n.mtime.Nanosecond()),
		CtimeNsec: uint32(n.ctime.Nanosecond()),
		Mode:      n.mode,
		Nlink:     n.nlink,
		UID:       n.uid,
		GID:       n.gid,
		Blksize:   4096,
	}
}

func (fs *MemFS) makeEntry(n *inode) *filesystem.Entry {
	return &filesystem.Entry{
		Inode:        n.id,
		Generation:   0,
		Attr:         fs.inodeToAttr(n),
		AttrTimeout:  time.Second,
		EntryTimeout: time.Second,
	}
}

// Init initializes the filesystem.
func (fs *MemFS) Init(capable uint64) (uint64, error) {
	log.Println("memfs: Init called")
	// Request readdirplus and atomic_o_trunc support
	var want uint64
	if capable&fuse.FuseDoReaddirplus != 0 {
		want |= fuse.FuseDoReaddirplus
	}
	if capable&fuse.FuseAtomicOTrunc != 0 {
		want |= fuse.FuseAtomicOTrunc
	}
	return want, nil
}

// Destroy cleans up the filesystem.
func (fs *MemFS) Destroy() {
	log.Println("memfs: Destroy called")
}

// Lookup looks up a directory entry by name.
func (fs *MemFS) Lookup(ctx filesystem.Context, parent uint64, name string) (*filesystem.Entry, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	p, ok := fs.inodes[parent]
	if !ok {
		return nil, syscall.ENOENT
	}
	if p.mode&syscall.S_IFDIR == 0 {
		return nil, syscall.ENOTDIR
	}
	childID, ok := p.children[name]
	if !ok {
		return nil, syscall.ENOENT
	}
	child, ok := fs.inodes[childID]
	if !ok {
		return nil, syscall.ENOENT
	}
	fs.lookups[child.id]++
	return fs.makeEntry(child), nil
}

// Forget decreases the lookup count for an inode.
func (fs *MemFS) Forget(ctx filesystem.Context, ino uint64, nlookup uint64) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	if count, ok := fs.lookups[ino]; ok {
		if count <= nlookup {
			delete(fs.lookups, ino)
		} else {
			fs.lookups[ino] = count - nlookup
		}
	}
}

// Getattr gets attributes for a file/directory.
func (fs *MemFS) Getattr(ctx filesystem.Context, ino uint64, handle *uint64) (*fuse.Attr, time.Duration, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, 0, syscall.ENOENT
	}
	attr := fs.inodeToAttr(n)
	return &attr, time.Second, nil
}

// Setattr sets attributes for a file/directory.
func (fs *MemFS) Setattr(ctx filesystem.Context, ino uint64, attr fuse.SetattrIn, handle *uint64, valid uint32) (*fuse.Attr, time.Duration, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, 0, syscall.ENOENT
	}
	now := time.Now()
	if valid&fuse.FattrMode != 0 {
		n.mode = (n.mode & syscall.S_IFMT) | (attr.Mode & ^uint32(syscall.S_IFMT))
	}
	if valid&fuse.FattrUID != 0 {
		n.uid = attr.UID
	}
	if valid&fuse.FattrGID != 0 {
		n.gid = attr.GID
	}
	if valid&fuse.FattrSize != 0 {
		if attr.Size < n.size {
			n.data = n.data[:attr.Size]
		} else if attr.Size > n.size {
			n.data = append(n.data, make([]byte, attr.Size-n.size)...)
		}
		n.size = attr.Size
	}
	if valid&fuse.FattrAtime != 0 {
		n.atime = time.Unix(int64(attr.Atime), int64(attr.AtimeNsec))
	}
	if valid&fuse.FattrMtime != 0 {
		n.mtime = time.Unix(int64(attr.Mtime), int64(attr.MtimeNsec))
	}
	n.ctime = now
	a := fs.inodeToAttr(n)
	return &a, time.Second, nil
}

// Mkdir creates a directory.
func (fs *MemFS) Mkdir(ctx filesystem.Context, parent uint64, name string, mode uint32, umask uint32) (*filesystem.Entry, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	p, ok := fs.inodes[parent]
	if !ok {
		return nil, syscall.ENOENT
	}
	if _, exists := p.children[name]; exists {
		return nil, syscall.EEXIST
	}

	now := time.Now()
	id := fs.allocID()
	child := &inode{
		id:       id,
		name:     name,
		mode:     syscall.S_IFDIR | (mode & ^umask),
		uid:      ctx.UID,
		gid:      ctx.GID,
		nlink:    2,
		atime:    now,
		mtime:    now,
		ctime:    now,
		children: make(map[string]uint64),
		parent:   parent,
		xattrs:   make(map[string][]byte),
	}
	fs.inodes[id] = child
	p.children[name] = id
	p.nlink++
	p.mtime = now
	fs.lookups[id]++
	return fs.makeEntry(child), nil
}

// Create creates and opens a file.
func (fs *MemFS) Create(ctx filesystem.Context, parent uint64, name string, mode uint32, killPriv bool, flags uint32, umask uint32) (*filesystem.Entry, *uint64, filesystem.OpenOptions, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	p, ok := fs.inodes[parent]
	if !ok {
		return nil, nil, filesystem.OpenOptions{}, syscall.ENOENT
	}
	if _, exists := p.children[name]; exists {
		return nil, nil, filesystem.OpenOptions{}, syscall.EEXIST
	}

	now := time.Now()
	id := fs.allocID()
	child := &inode{
		id:     id,
		name:   name,
		mode:   syscall.S_IFREG | (mode & ^umask),
		uid:    ctx.UID,
		gid:    ctx.GID,
		nlink:  1,
		atime:  now,
		mtime:  now,
		ctime:  now,
		data:   make([]byte, 0),
		parent: parent,
		xattrs: make(map[string][]byte),
	}
	fs.inodes[id] = child
	p.children[name] = id
	p.mtime = now
	fs.lookups[id]++

	handle := id // use inode id as handle for simplicity
	return fs.makeEntry(child), &handle, filesystem.OpenOptions{}, nil
}

// Mknod creates a file node.
func (fs *MemFS) Mknod(ctx filesystem.Context, parent uint64, name string, mode uint32, rdev uint32, umask uint32) (*filesystem.Entry, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	p, ok := fs.inodes[parent]
	if !ok {
		return nil, syscall.ENOENT
	}
	if _, exists := p.children[name]; exists {
		return nil, syscall.EEXIST
	}

	now := time.Now()
	id := fs.allocID()
	child := &inode{
		id:     id,
		name:   name,
		mode:   mode & ^umask,
		uid:    ctx.UID,
		gid:    ctx.GID,
		nlink:  1,
		atime:  now,
		mtime:  now,
		ctime:  now,
		data:   make([]byte, 0),
		parent: parent,
		xattrs: make(map[string][]byte),
	}
	fs.inodes[id] = child
	p.children[name] = id
	p.mtime = now
	fs.lookups[id]++
	return fs.makeEntry(child), nil
}

// Open opens a file (no-op for memfs, always succeeds).
func (fs *MemFS) Open(ctx filesystem.Context, ino uint64, killPriv bool, flags uint32) (*uint64, filesystem.OpenOptions, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	if _, ok := fs.inodes[ino]; !ok {
		return nil, filesystem.OpenOptions{}, syscall.ENOENT
	}
	handle := ino
	return &handle, filesystem.OpenOptions{}, nil
}

// Read reads data from a file.
func (fs *MemFS) Read(ctx filesystem.Context, ino uint64, handle uint64, offset uint64, size uint32, flags uint32) ([]byte, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, syscall.ENOENT
	}
	if offset >= uint64(len(n.data)) {
		return nil, nil
	}
	end := offset + uint64(size)
	if end > uint64(len(n.data)) {
		end = uint64(len(n.data))
	}
	return n.data[offset:end], nil
}

// Write writes data to a file.
func (fs *MemFS) Write(ctx filesystem.Context, ino uint64, handle uint64, data []byte, offset uint64, flags uint32) (uint32, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return 0, syscall.ENOENT
	}
	end := offset + uint64(len(data))
	if end > uint64(len(n.data)) {
		// Extend the file
		newData := make([]byte, end)
		copy(newData, n.data)
		n.data = newData
	}
	copy(n.data[offset:], data)
	n.size = uint64(len(n.data))
	n.mtime = time.Now()
	return uint32(len(data)), nil
}

// Unlink removes a file.
func (fs *MemFS) Unlink(ctx filesystem.Context, parent uint64, name string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	p, ok := fs.inodes[parent]
	if !ok {
		return syscall.ENOENT
	}
	childID, ok := p.children[name]
	if !ok {
		return syscall.ENOENT
	}
	child, ok := fs.inodes[childID]
	if !ok {
		return syscall.ENOENT
	}
	if child.mode&syscall.S_IFDIR != 0 {
		return syscall.EISDIR
	}
	delete(p.children, name)
	child.nlink--
	if child.nlink == 0 {
		delete(fs.inodes, childID)
	}
	p.mtime = time.Now()
	return nil
}

// Rmdir removes a directory.
func (fs *MemFS) Rmdir(ctx filesystem.Context, parent uint64, name string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	p, ok := fs.inodes[parent]
	if !ok {
		return syscall.ENOENT
	}
	childID, ok := p.children[name]
	if !ok {
		return syscall.ENOENT
	}
	child, ok := fs.inodes[childID]
	if !ok {
		return syscall.ENOENT
	}
	if child.mode&syscall.S_IFDIR == 0 {
		return syscall.ENOTDIR
	}
	if len(child.children) > 0 {
		return syscall.ENOTEMPTY
	}
	delete(p.children, name)
	delete(fs.inodes, childID)
	p.nlink--
	p.mtime = time.Now()
	return nil
}

// Rename renames a file/directory.
func (fs *MemFS) Rename(ctx filesystem.Context, olddir uint64, oldname string, newdir uint64, newname string, flags uint32) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	oldParent, ok := fs.inodes[olddir]
	if !ok {
		return syscall.ENOENT
	}
	childID, ok := oldParent.children[oldname]
	if !ok {
		return syscall.ENOENT
	}
	newParent, ok := fs.inodes[newdir]
	if !ok {
		return syscall.ENOENT
	}

	// Remove existing target if present
	if existingID, exists := newParent.children[newname]; exists {
		existing := fs.inodes[existingID]
		if existing != nil && existing.mode&syscall.S_IFDIR != 0 && len(existing.children) > 0 {
			return syscall.ENOTEMPTY
		}
		delete(fs.inodes, existingID)
	}

	delete(oldParent.children, oldname)
	newParent.children[newname] = childID
	child := fs.inodes[childID]
	if child != nil {
		child.name = newname
		child.parent = newdir
	}
	now := time.Now()
	oldParent.mtime = now
	newParent.mtime = now
	return nil
}

// Link creates a hard link.
func (fs *MemFS) Link(ctx filesystem.Context, ino uint64, newparent uint64, newname string) (*filesystem.Entry, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, syscall.ENOENT
	}
	if n.mode&syscall.S_IFDIR != 0 {
		return nil, syscall.EPERM
	}
	p, ok := fs.inodes[newparent]
	if !ok {
		return nil, syscall.ENOENT
	}
	if _, exists := p.children[newname]; exists {
		return nil, syscall.EEXIST
	}
	p.children[newname] = ino
	n.nlink++
	n.ctime = time.Now()
	fs.lookups[ino]++
	return fs.makeEntry(n), nil
}

// Symlink creates a symbolic link.
func (fs *MemFS) Symlink(ctx filesystem.Context, linkname string, parent uint64, name string) (*filesystem.Entry, error) {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	p, ok := fs.inodes[parent]
	if !ok {
		return nil, syscall.ENOENT
	}
	if _, exists := p.children[name]; exists {
		return nil, syscall.EEXIST
	}

	now := time.Now()
	id := fs.allocID()
	child := &inode{
		id:     id,
		name:   name,
		mode:   syscall.S_IFLNK | 0777,
		uid:    ctx.UID,
		gid:    ctx.GID,
		nlink:  1,
		atime:  now,
		mtime:  now,
		ctime:  now,
		data:   []byte(linkname),
		size:   uint64(len(linkname)),
		parent: parent,
		xattrs: make(map[string][]byte),
	}
	fs.inodes[id] = child
	p.children[name] = id
	p.mtime = now
	fs.lookups[id]++
	return fs.makeEntry(child), nil
}

// Readlink reads a symbolic link.
func (fs *MemFS) Readlink(ctx filesystem.Context, ino uint64) ([]byte, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, syscall.ENOENT
	}
	if n.mode&syscall.S_IFLNK == 0 {
		return nil, syscall.EINVAL
	}
	return n.data, nil
}

// Opendir opens a directory.
func (fs *MemFS) Opendir(ctx filesystem.Context, ino uint64, flags uint32) (*uint64, filesystem.OpenOptions, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, filesystem.OpenOptions{}, syscall.ENOENT
	}
	if n.mode&syscall.S_IFDIR == 0 {
		return nil, filesystem.OpenOptions{}, syscall.ENOTDIR
	}
	handle := ino
	return &handle, filesystem.OpenOptions{}, nil
}

// Readdir reads directory entries.
func (fs *MemFS) Readdir(ctx filesystem.Context, ino uint64, handle uint64, offset uint64, size uint32) ([]filesystem.DirEntry, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, syscall.ENOENT
	}

	// Build sorted entry list: ".", "..", then children
	var entries []filesystem.DirEntry
	idx := uint64(1)

	// "." entry
	entries = append(entries, filesystem.DirEntry{
		Ino:    ino,
		Offset: idx,
		Type:   syscall.S_IFDIR >> 12,
		Name:   ".",
	})
	idx++

	// ".." entry
	parentID := n.parent
	if parentID == 0 {
		parentID = ino
	}
	entries = append(entries, filesystem.DirEntry{
		Ino:    parentID,
		Offset: idx,
		Type:   syscall.S_IFDIR >> 12,
		Name:   "..",
	})
	idx++

	// Children
	for name, childID := range n.children {
		child, ok := fs.inodes[childID]
		if !ok {
			continue
		}
		entries = append(entries, filesystem.DirEntry{
			Ino:    childID,
			Offset: idx,
			Type:   child.mode >> 12,
			Name:   name,
		})
		idx++
	}

	// Apply offset
	if offset >= uint64(len(entries)) {
		return nil, nil
	}
	return entries[offset:], nil
}

// Readdirplus reads directory entries with attributes.
func (fs *MemFS) Readdirplus(ctx filesystem.Context, ino uint64, handle uint64, offset uint64, size uint32) ([]filesystem.ReaddirplusEntry, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, syscall.ENOENT
	}

	var entries []filesystem.ReaddirplusEntry
	idx := uint64(1)

	// "." entry
	entries = append(entries, filesystem.ReaddirplusEntry{
		Entry: *fs.makeEntry(n),
		DirEntry: filesystem.DirEntry{
			Ino:    ino,
			Offset: idx,
			Type:   syscall.S_IFDIR >> 12,
			Name:   ".",
		},
	})
	idx++

	// ".." entry
	parentID := n.parent
	if parentID == 0 {
		parentID = ino
	}
	parentNode := fs.inodes[parentID]
	if parentNode != nil {
		entries = append(entries, filesystem.ReaddirplusEntry{
			Entry: *fs.makeEntry(parentNode),
			DirEntry: filesystem.DirEntry{
				Ino:    parentID,
				Offset: idx,
				Type:   syscall.S_IFDIR >> 12,
				Name:   "..",
			},
		})
	}
	idx++

	// Children
	for name, childID := range n.children {
		child, ok := fs.inodes[childID]
		if !ok {
			continue
		}
		entries = append(entries, filesystem.ReaddirplusEntry{
			Entry: *fs.makeEntry(child),
			DirEntry: filesystem.DirEntry{
				Ino:    childID,
				Offset: idx,
				Type:   child.mode >> 12,
				Name:   name,
			},
		})
		idx++
	}

	if offset >= uint64(len(entries)) {
		return nil, nil
	}
	return entries[offset:], nil
}

// Release releases an open file (no-op for memfs).
func (fs *MemFS) Release(ctx filesystem.Context, ino uint64, flags uint32, handle uint64, flush bool, flockRelease bool, lockOwner *uint64) error {
	return nil
}

// Releasedir releases an open directory (no-op for memfs).
func (fs *MemFS) Releasedir(ctx filesystem.Context, ino uint64, flags uint32, handle uint64) error {
	return nil
}

// Flush flushes a file (no-op for memfs).
func (fs *MemFS) Flush(ctx filesystem.Context, ino uint64, handle uint64, lockOwner uint64) error {
	return nil
}

// Fsync synchronizes file contents (no-op for memfs).
func (fs *MemFS) Fsync(ctx filesystem.Context, ino uint64, datasync bool, handle uint64) error {
	return nil
}

// Statfs gets filesystem statistics.
func (fs *MemFS) Statfs(ctx filesystem.Context, ino uint64) (*syscall.Statfs_t, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	return &syscall.Statfs_t{
		Bsize:   4096,
		Blocks:  1024 * 1024,
		Bfree:   1024 * 512,
		Bavail:  1024 * 512,
		Files:   uint64(len(fs.inodes)),
		Ffree:   1024*1024 - uint64(len(fs.inodes)),
		Namelen: 255,
		Frsize:  4096,
	}, nil
}

// Access checks file access permissions (always allow for memfs).
func (fs *MemFS) Access(ctx filesystem.Context, ino uint64, mask uint32) error {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	if _, ok := fs.inodes[ino]; !ok {
		return syscall.ENOENT
	}
	return nil
}

// Setxattr sets an extended attribute.
func (fs *MemFS) Setxattr(ctx filesystem.Context, ino uint64, name string, value []byte, flags uint32) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return syscall.ENOENT
	}
	if n.xattrs == nil {
		n.xattrs = make(map[string][]byte)
	}
	n.xattrs[name] = append([]byte(nil), value...)
	return nil
}

// Getxattr gets an extended attribute.
func (fs *MemFS) Getxattr(ctx filesystem.Context, ino uint64, name string, size uint32) (*filesystem.GetxattrReply, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, syscall.ENOENT
	}
	val, ok := n.xattrs[name]
	if !ok {
		return nil, syscall.ENODATA
	}
	if size == 0 {
		return &filesystem.GetxattrReply{IsSize: true, Size: uint32(len(val))}, nil
	}
	return &filesystem.GetxattrReply{Value: val}, nil
}

// Listxattr lists extended attribute names.
func (fs *MemFS) Listxattr(ctx filesystem.Context, ino uint64, size uint32) (*filesystem.ListxattrReply, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return nil, syscall.ENOENT
	}
	var buf []byte
	for name := range n.xattrs {
		buf = append(buf, []byte(name)...)
		buf = append(buf, 0)
	}
	if size == 0 {
		return &filesystem.ListxattrReply{IsSize: true, Size: uint32(len(buf))}, nil
	}
	return &filesystem.ListxattrReply{Names: buf}, nil
}

// Removexattr removes an extended attribute.
func (fs *MemFS) Removexattr(ctx filesystem.Context, ino uint64, name string) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	n, ok := fs.inodes[ino]
	if !ok {
		return syscall.ENOENT
	}
	if _, ok := n.xattrs[name]; !ok {
		return syscall.ENODATA
	}
	delete(n.xattrs, name)
	return nil
}

func main() {
	socket := flag.String("socket", "/tmp/virtiofsd-memfs.sock", "vhost-user socket path")
	logLevel := flag.String("log-level", "info", "log level: error, warn, info, debug, trace")
	flag.Parse()

	log.Println("Starting MemFS example (in-memory virtio-fs backend)")
	opts := virtiofsd.DefaultOptions()
	opts.LogLevel = *logLevel
	if err := virtiofsd.Serve(*socket, NewMemFS(), opts); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
