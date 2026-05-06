// Package main demonstrates a passthrough virtio-fs filesystem.
//
// It exposes a local directory tree to the guest VM via virtio-fs.
// All filesystem operations are forwarded to the underlying host filesystem.
//
// Usage:
//
//	./passthrough -socket /tmp/virtiofsd-pt.sock -source /path/to/share
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	virtiofsd "github.com/virtiofsd/go-virtiofsd"
	"github.com/virtiofsd/go-virtiofsd/filesystem"
	"github.com/virtiofsd/go-virtiofsd/fuse"
	"golang.org/x/sys/unix"
)

// inodeInfo maps an inode number to its host path and device/inode pair.
type inodeInfo struct {
	path string
	dev  uint64
	ino  uint64
}

// handleInfo tracks an open file descriptor.
type handleInfo struct {
	f    *os.File
	path string
}

// PassthroughFS forwards all operations to a host directory.
type PassthroughFS struct {
	filesystem.DefaultFileSystem

	source string

	mu     sync.RWMutex
	inodes map[uint64]*inodeInfo
	byKey  map[[2]uint64]uint64 // (dev, ino) -> our inode id
	nextID atomic.Uint64

	hmu     sync.Mutex
	handles map[uint64]*handleInfo
	nextH   atomic.Uint64
}

// NewPassthroughFS creates a new passthrough filesystem rooted at source.
func NewPassthroughFS(source string) (*PassthroughFS, error) {
	abs, err := filepath.Abs(source)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", abs)
	}

	fs := &PassthroughFS{
		source:  abs,
		inodes:  make(map[uint64]*inodeInfo),
		byKey:   make(map[[2]uint64]uint64),
		handles: make(map[uint64]*handleInfo),
	}
	fs.nextID.Store(2)
	fs.nextH.Store(1)

	/* Register root inode */
	stat := info.Sys().(*syscall.Stat_t)
	fs.inodes[fuse.RootID] = &inodeInfo{
		path: abs,
		dev:  stat.Dev,
		ino:  stat.Ino,
	}
	fs.byKey[[2]uint64{stat.Dev, stat.Ino}] = fuse.RootID

	return fs, nil
}

func (fs *PassthroughFS) allocID() uint64 {
	return fs.nextID.Add(1)
}

func (fs *PassthroughFS) allocHandle() uint64 {
	return fs.nextH.Add(1)
}

func (fs *PassthroughFS) getInode(id uint64) (*inodeInfo, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()
	info, ok := fs.inodes[id]
	if !ok {
		return nil, syscall.ENOENT
	}
	return info, nil
}

/* registerPath ensures the path has an inode entry and returns its id. */
func (fs *PassthroughFS) registerPath(path string, stat *syscall.Stat_t) uint64 {
	key := [2]uint64{stat.Dev, stat.Ino}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if id, ok := fs.byKey[key]; ok {
		/* Update path in case of hard link */
		fs.inodes[id].path = path
		return id
	}
	id := fs.allocID()
	fs.inodes[id] = &inodeInfo{path: path, dev: stat.Dev, ino: stat.Ino}
	fs.byKey[key] = id
	return id
}

func statToAttr(id uint64, st *syscall.Stat_t) fuse.Attr {
	return fuse.Attr{
		Ino:       id,
		Size:      uint64(st.Size),
		Blocks:    uint64(st.Blocks),
		Atime:     uint64(st.Atim.Sec),
		Mtime:     uint64(st.Mtim.Sec),
		Ctime:     uint64(st.Ctim.Sec),
		AtimeNsec: uint32(st.Atim.Nsec),
		MtimeNsec: uint32(st.Mtim.Nsec),
		CtimeNsec: uint32(st.Ctim.Nsec),
		Mode:      st.Mode,
		Nlink:     uint32(st.Nlink),
		UID:       st.Uid,
		GID:       st.Gid,
		Rdev:      uint32(st.Rdev),
		Blksize:   uint32(st.Blksize),
	}
}

func (fs *PassthroughFS) Init(capable uint64) (uint64, error) {
	var want uint64
	if capable&fuse.FuseDoReaddirplus != 0 {
		want |= fuse.FuseDoReaddirplus
	}
	if capable&fuse.FuseAtomicOTrunc != 0 {
		want |= fuse.FuseAtomicOTrunc
	}
	return want, nil
}

func (fs *PassthroughFS) Lookup(ctx filesystem.Context, parent uint64, name string) (*filesystem.Entry, error) {
	pinfo, err := fs.getInode(parent)
	if err != nil {
		return nil, err
	}
	childPath := filepath.Join(pinfo.path, name)
	var st syscall.Stat_t
	if err := syscall.Lstat(childPath, &st); err != nil {
		return nil, err
	}
	id := fs.registerPath(childPath, &st)
	return &filesystem.Entry{
		Inode:        id,
		Attr:         statToAttr(id, &st),
		AttrTimeout:  time.Second,
		EntryTimeout: time.Second,
	}, nil
}

func (fs *PassthroughFS) Getattr(ctx filesystem.Context, ino uint64, handle *uint64) (*fuse.Attr, time.Duration, error) {
	info, err := fs.getInode(ino)
	if err != nil {
		return nil, 0, err
	}
	var st syscall.Stat_t
	if err := syscall.Lstat(info.path, &st); err != nil {
		return nil, 0, err
	}
	attr := statToAttr(ino, &st)
	return &attr, time.Second, nil
}

func (fs *PassthroughFS) Setattr(ctx filesystem.Context, ino uint64, attr fuse.SetattrIn, handle *uint64, valid uint32) (*fuse.Attr, time.Duration, error) {
	info, err := fs.getInode(ino)
	if err != nil {
		return nil, 0, err
	}
	if valid&fuse.FattrMode != 0 {
		if err := os.Chmod(info.path, os.FileMode(attr.Mode&0o7777)); err != nil {
			return nil, 0, err
		}
	}
	if valid&(fuse.FattrUID|fuse.FattrGID) != 0 {
		uid, gid := -1, -1
		if valid&fuse.FattrUID != 0 {
			uid = int(attr.UID)
		}
		if valid&fuse.FattrGID != 0 {
			gid = int(attr.GID)
		}
		if err := os.Lchown(info.path, uid, gid); err != nil {
			return nil, 0, err
		}
	}
	if valid&fuse.FattrSize != 0 {
		if err := os.Truncate(info.path, int64(attr.Size)); err != nil {
			return nil, 0, err
		}
	}
	if valid&(fuse.FattrAtime|fuse.FattrMtime) != 0 {
		atime := time.Unix(int64(attr.Atime), int64(attr.AtimeNsec))
		mtime := time.Unix(int64(attr.Mtime), int64(attr.MtimeNsec))
		if err := os.Chtimes(info.path, atime, mtime); err != nil {
			return nil, 0, err
		}
	}
	return fs.Getattr(ctx, ino, handle)
}

func (fs *PassthroughFS) Mkdir(ctx filesystem.Context, parent uint64, name string, mode uint32, umask uint32) (*filesystem.Entry, error) {
	pinfo, err := fs.getInode(parent)
	if err != nil {
		return nil, err
	}
	childPath := filepath.Join(pinfo.path, name)
	if err := syscall.Mkdir(childPath, mode&^umask); err != nil {
		return nil, err
	}
	return fs.Lookup(ctx, parent, name)
}

func (fs *PassthroughFS) Mknod(ctx filesystem.Context, parent uint64, name string, mode uint32, rdev uint32, umask uint32) (*filesystem.Entry, error) {
	pinfo, err := fs.getInode(parent)
	if err != nil {
		return nil, err
	}
	childPath := filepath.Join(pinfo.path, name)
	if err := syscall.Mknod(childPath, mode&^umask, int(rdev)); err != nil {
		return nil, err
	}
	return fs.Lookup(ctx, parent, name)
}

func (fs *PassthroughFS) Unlink(ctx filesystem.Context, parent uint64, name string) error {
	pinfo, err := fs.getInode(parent)
	if err != nil {
		return err
	}
	return syscall.Unlink(filepath.Join(pinfo.path, name))
}

func (fs *PassthroughFS) Rmdir(ctx filesystem.Context, parent uint64, name string) error {
	pinfo, err := fs.getInode(parent)
	if err != nil {
		return err
	}
	return syscall.Rmdir(filepath.Join(pinfo.path, name))
}

func (fs *PassthroughFS) Rename(ctx filesystem.Context, olddir uint64, oldname string, newdir uint64, newname string, flags uint32) error {
	oldInfo, err := fs.getInode(olddir)
	if err != nil {
		return err
	}
	newInfo, err := fs.getInode(newdir)
	if err != nil {
		return err
	}
	return syscall.Rename(
		filepath.Join(oldInfo.path, oldname),
		filepath.Join(newInfo.path, newname),
	)
}

func (fs *PassthroughFS) Symlink(ctx filesystem.Context, linkname string, parent uint64, name string) (*filesystem.Entry, error) {
	pinfo, err := fs.getInode(parent)
	if err != nil {
		return nil, err
	}
	childPath := filepath.Join(pinfo.path, name)
	if err := os.Symlink(linkname, childPath); err != nil {
		return nil, err
	}
	return fs.Lookup(ctx, parent, name)
}

func (fs *PassthroughFS) Readlink(ctx filesystem.Context, ino uint64) ([]byte, error) {
	info, err := fs.getInode(ino)
	if err != nil {
		return nil, err
	}
	target, err := os.Readlink(info.path)
	if err != nil {
		return nil, err
	}
	return []byte(target), nil
}

func (fs *PassthroughFS) Link(ctx filesystem.Context, ino uint64, newparent uint64, newname string) (*filesystem.Entry, error) {
	info, err := fs.getInode(ino)
	if err != nil {
		return nil, err
	}
	pinfo, err := fs.getInode(newparent)
	if err != nil {
		return nil, err
	}
	newPath := filepath.Join(pinfo.path, newname)
	if err := os.Link(info.path, newPath); err != nil {
		return nil, err
	}
	return fs.Lookup(filesystem.Context{}, newparent, newname)
}

func (fs *PassthroughFS) Open(ctx filesystem.Context, ino uint64, killPriv bool, flags uint32) (*uint64, filesystem.OpenOptions, error) {
	info, err := fs.getInode(ino)
	if err != nil {
		return nil, filesystem.OpenOptions{}, err
	}
	f, err := os.OpenFile(info.path, int(flags)&^syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, filesystem.OpenOptions{}, err
	}
	h := fs.allocHandle()
	fs.hmu.Lock()
	fs.handles[h] = &handleInfo{f: f, path: info.path}
	fs.hmu.Unlock()
	return &h, filesystem.OpenOptions{}, nil
}

func (fs *PassthroughFS) Create(ctx filesystem.Context, parent uint64, name string, mode uint32, killPriv bool, flags uint32, umask uint32) (*filesystem.Entry, *uint64, filesystem.OpenOptions, error) {
	pinfo, err := fs.getInode(parent)
	if err != nil {
		return nil, nil, filesystem.OpenOptions{}, err
	}
	childPath := filepath.Join(pinfo.path, name)
	f, err := os.OpenFile(childPath, int(flags)|os.O_CREATE|os.O_EXCL, os.FileMode(mode&^umask))
	if err != nil {
		return nil, nil, filesystem.OpenOptions{}, err
	}
	entry, err := fs.Lookup(ctx, parent, name)
	if err != nil {
		f.Close()
		return nil, nil, filesystem.OpenOptions{}, err
	}
	h := fs.allocHandle()
	fs.hmu.Lock()
	fs.handles[h] = &handleInfo{f: f, path: childPath}
	fs.hmu.Unlock()
	return entry, &h, filesystem.OpenOptions{}, nil
}

func (fs *PassthroughFS) Read(ctx filesystem.Context, ino uint64, handle uint64, offset uint64, size uint32, flags uint32) ([]byte, error) {
	fs.hmu.Lock()
	hi, ok := fs.handles[handle]
	fs.hmu.Unlock()
	if !ok {
		return nil, syscall.EBADF
	}
	buf := make([]byte, size)
	n, err := hi.f.ReadAt(buf, int64(offset))
	if err != nil && err != io.EOF {
		return nil, err
	}
	return buf[:n], nil
}

func (fs *PassthroughFS) Write(ctx filesystem.Context, ino uint64, handle uint64, data []byte, offset uint64, flags uint32) (uint32, error) {
	fs.hmu.Lock()
	hi, ok := fs.handles[handle]
	fs.hmu.Unlock()
	if !ok {
		return 0, syscall.EBADF
	}
	
	// Use pwrite syscall directly to bypass Go's O_APPEND restriction
	// pwrite ignores O_APPEND and writes at the specified offset
	n, err := unix.Pwrite(int(hi.f.Fd()), data, int64(offset))
	if err != nil {
		return 0, err
	}
	return uint32(n), nil
}

func (fs *PassthroughFS) Flush(ctx filesystem.Context, ino uint64, handle uint64, lockOwner uint64) error {
	return nil
}

func (fs *PassthroughFS) Fsync(ctx filesystem.Context, ino uint64, datasync bool, handle uint64) error {
	fs.hmu.Lock()
	hi, ok := fs.handles[handle]
	fs.hmu.Unlock()
	if !ok {
		return syscall.EBADF
	}
	if datasync {
		return hi.f.Sync()
	}
	return hi.f.Sync()
}

func (fs *PassthroughFS) Release(ctx filesystem.Context, ino uint64, flags uint32, handle uint64, flush bool, flockRelease bool, lockOwner *uint64) error {
	fs.hmu.Lock()
	hi, ok := fs.handles[handle]
	if ok {
		delete(fs.handles, handle)
	}
	fs.hmu.Unlock()
	if ok && hi.f != nil {
		return hi.f.Close()
	}
	return nil
}

func (fs *PassthroughFS) Opendir(ctx filesystem.Context, ino uint64, flags uint32) (*uint64, filesystem.OpenOptions, error) {
	info, err := fs.getInode(ino)
	if err != nil {
		return nil, filesystem.OpenOptions{}, err
	}
	f, err := os.Open(info.path)
	if err != nil {
		return nil, filesystem.OpenOptions{}, err
	}
	h := fs.allocHandle()
	fs.hmu.Lock()
	fs.handles[h] = &handleInfo{f: f, path: info.path}
	fs.hmu.Unlock()
	return &h, filesystem.OpenOptions{}, nil
}

func (fs *PassthroughFS) Readdir(ctx filesystem.Context, ino uint64, handle uint64, offset uint64, size uint32) ([]filesystem.DirEntry, error) {
	info, err := fs.getInode(ino)
	if err != nil {
		return nil, err
	}
	dirEntries, err := os.ReadDir(info.path)
	if err != nil {
		return nil, err
	}

	var entries []filesystem.DirEntry
	idx := uint64(1)

	/* "." */
	entries = append(entries, filesystem.DirEntry{
		Ino: ino, Offset: idx, Type: syscall.S_IFDIR >> 12, Name: ".",
	})
	idx++

	/* ".." */
	entries = append(entries, filesystem.DirEntry{
		Ino: ino, Offset: idx, Type: syscall.S_IFDIR >> 12, Name: "..",
	})
	idx++

	for _, de := range dirEntries {
		dtype := uint32(syscall.S_IFREG >> 12)
		if de.IsDir() {
			dtype = syscall.S_IFDIR >> 12
		} else if de.Type()&os.ModeSymlink != 0 {
			dtype = syscall.S_IFLNK >> 12
		}
		entries = append(entries, filesystem.DirEntry{
			Ino:    0, /* will be resolved on lookup */
			Offset: idx,
			Type:   dtype,
			Name:   de.Name(),
		})
		idx++
	}

	if offset >= uint64(len(entries)) {
		return nil, nil
	}
	return entries[offset:], nil
}

func (fs *PassthroughFS) Readdirplus(ctx filesystem.Context, ino uint64, handle uint64, offset uint64, size uint32) ([]filesystem.ReaddirplusEntry, error) {
	info, err := fs.getInode(ino)
	if err != nil {
		return nil, err
	}
	dirEntries, err := os.ReadDir(info.path)
	if err != nil {
		return nil, err
	}

	var entries []filesystem.ReaddirplusEntry
	idx := uint64(1)

	/* "." - use Getattr for current directory */
	selfAttr, _, _ := fs.Getattr(ctx, ino, nil)
	if selfAttr == nil {
		selfAttr = &fuse.Attr{Ino: ino}
	}
	entries = append(entries, filesystem.ReaddirplusEntry{
		Entry: filesystem.Entry{
			Inode: ino, Attr: *selfAttr,
			AttrTimeout: time.Second, EntryTimeout: time.Second,
		},
		DirEntry: filesystem.DirEntry{
			Ino: ino, Offset: idx, Type: syscall.S_IFDIR >> 12, Name: ".",
		},
	})
	idx++

	/* ".." - compute parent from path */
	parentIno := uint64(1) // default to root
	if ino != 1 {
		parentPath := filepath.Dir(info.path)
		// Try to find parent inode from the path
		fs.mu.RLock()
		for id, ii := range fs.inodes {
			if ii.path == parentPath {
				parentIno = id
				break
			}
		}
		fs.mu.RUnlock()
	}
	parentAttr, _, _ := fs.Getattr(ctx, parentIno, nil)
	if parentAttr == nil {
		parentAttr = &fuse.Attr{Ino: parentIno}
	}
	entries = append(entries, filesystem.ReaddirplusEntry{
		Entry: filesystem.Entry{
			Inode: parentIno, Attr: *parentAttr,
			AttrTimeout: time.Second, EntryTimeout: time.Second,
		},
		DirEntry: filesystem.DirEntry{
			Ino: parentIno, Offset: idx, Type: syscall.S_IFDIR >> 12, Name: "..",
		},
	})
	idx++

	for _, de := range dirEntries {
		dtype := uint32(syscall.S_IFREG >> 12)
		if de.IsDir() {
			dtype = syscall.S_IFDIR >> 12
		} else if de.Type()&os.ModeSymlink != 0 {
			dtype = syscall.S_IFLNK >> 12
		}

		// Lookup each entry to get full attributes
		childEntry, lookupErr := fs.Lookup(ctx, ino, de.Name())
		if lookupErr != nil || childEntry == nil {
			// If lookup fails, create a minimal entry with inode=0
			childEntry = &filesystem.Entry{
				Inode: 0, Generation: 0,
				AttrTimeout: time.Second, EntryTimeout: time.Second,
			}
		}

		entries = append(entries, filesystem.ReaddirplusEntry{
			Entry: *childEntry,
			DirEntry: filesystem.DirEntry{
				Ino:    childEntry.Inode,
				Offset: idx,
				Type:   dtype,
				Name:   de.Name(),
			},
		})
		idx++
	}

	if offset >= uint64(len(entries)) {
		return nil, nil
	}
	return entries[offset:], nil
}

func (fs *PassthroughFS) Releasedir(ctx filesystem.Context, ino uint64, flags uint32, handle uint64) error {
	fs.hmu.Lock()
	hi, ok := fs.handles[handle]
	if ok {
		delete(fs.handles, handle)
	}
	fs.hmu.Unlock()
	if ok && hi.f != nil {
		return hi.f.Close()
	}
	return nil
}

func (fs *PassthroughFS) Statfs(ctx filesystem.Context, ino uint64) (*syscall.Statfs_t, error) {
	info, err := fs.getInode(ino)
	if err != nil {
		return nil, err
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(info.path, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (fs *PassthroughFS) Access(ctx filesystem.Context, ino uint64, mask uint32) error {
	info, err := fs.getInode(ino)
	if err != nil {
		return err
	}
	return syscall.Access(info.path, mask)
}

func main() {
	socket := flag.String("socket", "/tmp/virtiofsd-pt.sock", "vhost-user socket path")
	source := flag.String("source", "/tmp/shared", "host directory to share")
	logLevel := flag.String("log-level", "info", "log level: error, warn, info, debug, trace")
	flag.Parse()

	log.Printf("Starting passthrough example (sharing %s)", *source)
	fs, err := NewPassthroughFS(*source)
	if err != nil {
		log.Fatalf("init passthrough: %v", err)
	}
	opts := virtiofsd.DefaultOptions()
	opts.LogLevel = *logLevel
	if err := virtiofsd.Serve(*socket, fs, opts); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
