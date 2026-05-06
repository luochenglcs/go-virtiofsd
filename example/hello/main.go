// Package main demonstrates a minimal read-only virtio-fs filesystem.
//
// It exposes a single file "hello" containing "Hello, virtio-fs!\n".
//
// Usage:
//
//	./hello -socket /tmp/virtiofsd-hello.sock
package main

import (
	"flag"
	"log"
	"syscall"
	"time"

	virtiofsd "github.com/virtiofsd/go-virtiofsd"
	"github.com/virtiofsd/go-virtiofsd/filesystem"
	"github.com/virtiofsd/go-virtiofsd/fuse"
)

const (
	helloIno  uint64 = 2
	helloName        = "hello"
)

var helloContent = []byte("Hello, virtio-fs!\n")

// HelloFS is a minimal read-only filesystem with a single file.
type HelloFS struct {
	filesystem.DefaultFileSystem
}

func (fs *HelloFS) Init(capable uint64) (uint64, error) {
	return 0, nil
}

func (fs *HelloFS) Lookup(ctx filesystem.Context, parent uint64, name string) (*filesystem.Entry, error) {
	if parent != fuse.RootID || name != helloName {
		return nil, syscall.ENOENT
	}
	return fs.helloEntry(), nil
}

func (fs *HelloFS) Getattr(ctx filesystem.Context, ino uint64, handle *uint64) (*fuse.Attr, time.Duration, error) {
	switch ino {
	case fuse.RootID:
		attr := &fuse.Attr{
			Ino:   fuse.RootID,
			Mode:  syscall.S_IFDIR | 0555,
			Nlink: 2,
		}
		return attr, time.Second, nil
	case helloIno:
		attr := fs.helloAttr()
		return &attr, time.Second, nil
	}
	return nil, 0, syscall.ENOENT
}

func (fs *HelloFS) Opendir(ctx filesystem.Context, ino uint64, flags uint32) (*uint64, filesystem.OpenOptions, error) {
	if ino != fuse.RootID {
		return nil, filesystem.OpenOptions{}, syscall.ENOTDIR
	}
	h := ino
	return &h, filesystem.OpenOptions{}, nil
}

func (fs *HelloFS) Readdir(ctx filesystem.Context, ino uint64, handle uint64, offset uint64, size uint32) ([]filesystem.DirEntry, error) {
	if ino != fuse.RootID {
		return nil, syscall.ENOTDIR
	}
	entries := []filesystem.DirEntry{
		{Ino: fuse.RootID, Offset: 1, Type: syscall.S_IFDIR >> 12, Name: "."},
		{Ino: fuse.RootID, Offset: 2, Type: syscall.S_IFDIR >> 12, Name: ".."},
		{Ino: helloIno, Offset: 3, Type: syscall.S_IFREG >> 12, Name: helloName},
	}
	if offset >= uint64(len(entries)) {
		return nil, nil
	}
	return entries[offset:], nil
}

func (fs *HelloFS) Open(ctx filesystem.Context, ino uint64, killPriv bool, flags uint32) (*uint64, filesystem.OpenOptions, error) {
	if ino != helloIno {
		return nil, filesystem.OpenOptions{}, syscall.ENOENT
	}
	h := ino
	return &h, filesystem.OpenOptions{}, nil
}

func (fs *HelloFS) Read(ctx filesystem.Context, ino uint64, handle uint64, offset uint64, size uint32, flags uint32) ([]byte, error) {
	if ino != helloIno {
		return nil, syscall.ENOENT
	}
	if offset >= uint64(len(helloContent)) {
		return nil, nil
	}
	end := offset + uint64(size)
	if end > uint64(len(helloContent)) {
		end = uint64(len(helloContent))
	}
	return helloContent[offset:end], nil
}

func (fs *HelloFS) Statfs(ctx filesystem.Context, ino uint64) (*syscall.Statfs_t, error) {
	return &syscall.Statfs_t{
		Bsize:   4096,
		Blocks:  1,
		Bfree:   0,
		Bavail:  0,
		Files:   2,
		Ffree:   0,
		Namelen: 255,
		Frsize:  4096,
	}, nil
}

func (fs *HelloFS) Access(ctx filesystem.Context, ino uint64, mask uint32) error {
	switch ino {
	case fuse.RootID, helloIno:
		return nil
	}
	return syscall.ENOENT
}

func (fs *HelloFS) Release(ctx filesystem.Context, ino uint64, flags uint32, handle uint64, flush bool, flockRelease bool, lockOwner *uint64) error {
	return nil
}

func (fs *HelloFS) Releasedir(ctx filesystem.Context, ino uint64, flags uint32, handle uint64) error {
	return nil
}

func (fs *HelloFS) helloEntry() *filesystem.Entry {
	return &filesystem.Entry{
		Inode:        helloIno,
		Attr:         fs.helloAttr(),
		AttrTimeout:  time.Second,
		EntryTimeout: time.Second,
	}
}

func (fs *HelloFS) helloAttr() fuse.Attr {
	return fuse.Attr{
		Ino:   helloIno,
		Size:  uint64(len(helloContent)),
		Mode:  syscall.S_IFREG | 0444,
		Nlink: 1,
	}
}

func main() {
	socket := flag.String("socket", "/tmp/virtiofsd-hello.sock", "vhost-user socket path")
	flag.Parse()

	log.Println("Starting hello example (read-only single-file virtio-fs)")
	if err := virtiofsd.Serve(*socket, &HelloFS{}, nil); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
