// Package filesystem provides a default (no-op) implementation of the FileSystem interface.
package filesystem

import (
	"syscall"
	"time"

	"github.com/virtiofsd/go-virtiofsd/fuse"
)

// DefaultFileSystem provides default ENOSYS implementations for all FileSystem methods.
// Embed this in your own struct to only override the methods you need.
type DefaultFileSystem struct{}

var _ FileSystem = (*DefaultFileSystem)(nil)

func (fs *DefaultFileSystem) Init(capable uint64) (uint64, error) {
	return 0, nil
}

func (fs *DefaultFileSystem) Destroy() {}

func (fs *DefaultFileSystem) Lookup(ctx Context, parent uint64, name string) (*Entry, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Forget(ctx Context, inode uint64, nlookup uint64) {}

func (fs *DefaultFileSystem) BatchForget(ctx Context, requests []ForgetRequest) {
	for _, req := range requests {
		fs.Forget(ctx, req.Inode, req.Nlookup)
	}
}

func (fs *DefaultFileSystem) Getattr(ctx Context, inode uint64, handle *uint64) (*fuse.Attr, time.Duration, error) {
	return nil, 0, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Setattr(ctx Context, inode uint64, attr fuse.SetattrIn, handle *uint64, valid uint32) (*fuse.Attr, time.Duration, error) {
	return nil, 0, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Readlink(ctx Context, inode uint64) ([]byte, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Symlink(ctx Context, linkname string, parent uint64, name string) (*Entry, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Mknod(ctx Context, parent uint64, name string, mode uint32, rdev uint32, umask uint32) (*Entry, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Mkdir(ctx Context, parent uint64, name string, mode uint32, umask uint32) (*Entry, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Unlink(ctx Context, parent uint64, name string) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Rmdir(ctx Context, parent uint64, name string) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Rename(ctx Context, olddir uint64, oldname string, newdir uint64, newname string, flags uint32) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Link(ctx Context, inode uint64, newparent uint64, newname string) (*Entry, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Open(ctx Context, inode uint64, killPriv bool, flags uint32) (*uint64, OpenOptions, error) {
	return nil, OpenOptions{}, nil
}

func (fs *DefaultFileSystem) Create(ctx Context, parent uint64, name string, mode uint32, killPriv bool, flags uint32, umask uint32) (*Entry, *uint64, OpenOptions, error) {
	return nil, nil, OpenOptions{}, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Read(ctx Context, inode uint64, handle uint64, offset uint64, size uint32, flags uint32) ([]byte, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Write(ctx Context, inode uint64, handle uint64, data []byte, offset uint64, flags uint32) (uint32, error) {
	return 0, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Flush(ctx Context, inode uint64, handle uint64, lockOwner uint64) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Fsync(ctx Context, inode uint64, datasync bool, handle uint64) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Fallocate(ctx Context, inode uint64, handle uint64, mode uint32, offset uint64, length uint64) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Release(ctx Context, inode uint64, flags uint32, handle uint64, flush bool, flockRelease bool, lockOwner *uint64) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Statfs(ctx Context, inode uint64) (*syscall.Statfs_t, error) {
	st := &syscall.Statfs_t{
		Namelen: 255,
		Bsize:   512,
	}
	return st, nil
}

func (fs *DefaultFileSystem) Setxattr(ctx Context, inode uint64, name string, value []byte, flags uint32) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Getxattr(ctx Context, inode uint64, name string, size uint32) (*GetxattrReply, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Listxattr(ctx Context, inode uint64, size uint32) (*ListxattrReply, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Removexattr(ctx Context, inode uint64, name string) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Opendir(ctx Context, inode uint64, flags uint32) (*uint64, OpenOptions, error) {
	return nil, OpenOptions{}, nil
}

func (fs *DefaultFileSystem) Readdir(ctx Context, inode uint64, handle uint64, offset uint64, size uint32) ([]DirEntry, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Readdirplus(ctx Context, inode uint64, handle uint64, offset uint64, size uint32) ([]ReaddirplusEntry, error) {
	return nil, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Releasedir(ctx Context, inode uint64, flags uint32, handle uint64) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Fsyncdir(ctx Context, inode uint64, datasync bool, handle uint64) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Access(ctx Context, inode uint64, mask uint32) error {
	return syscall.ENOSYS
}

func (fs *DefaultFileSystem) Lseek(ctx Context, inode uint64, handle uint64, offset uint64, whence uint32) (uint64, error) {
	return 0, syscall.ENOSYS
}

func (fs *DefaultFileSystem) CopyFileRange(ctx Context, inodeIn uint64, handleIn uint64, offsetIn uint64,
	inodeOut uint64, handleOut uint64, offsetOut uint64, length uint64, flags uint64) (uint32, error) {
	return 0, syscall.ENOSYS
}

func (fs *DefaultFileSystem) Syncfs(ctx Context, inode uint64) error {
	return syscall.ENOSYS
}
