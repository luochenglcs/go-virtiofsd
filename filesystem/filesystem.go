// Package filesystem defines the FileSystem interface that users must implement
// to provide their own filesystem operations (lookup, readlink, etc.).
package filesystem

import (
	"io"
	"syscall"
	"time"

	"github.com/virtiofsd/go-virtiofsd/fuse"
)

// Context carries the caller's identity for each FUSE request.
type Context struct {
	UID uint32
	GID uint32
	Pid int32
}

// Entry represents information about a path in the filesystem.
type Entry struct {
	// Inode that uniquely identifies this path. Setting to 0 means negative entry.
	Inode uint64

	// Generation number for this entry (useful for NFS export).
	Generation uint64

	// Inode attributes.
	Attr fuse.Attr

	// How long the attributes should be considered valid.
	AttrTimeout time.Duration

	// How long the name should be considered valid.
	EntryTimeout time.Duration
}

// ToEntryOut converts Entry to the wire-format EntryOut.
func (e *Entry) ToEntryOut() fuse.EntryOut {
	return fuse.EntryOut{
		Nodeid:         e.Inode,
		Generation:     e.Generation,
		EntryValid:     uint64(e.EntryTimeout / time.Second),
		AttrValid:      uint64(e.AttrTimeout / time.Second),
		EntryValidNsec: uint32(e.EntryTimeout % time.Second),
		AttrValidNsec:  uint32(e.AttrTimeout % time.Second),
		Attr:           e.Attr,
	}
}

// DirEntry represents a directory entry returned by Readdir.
type DirEntry struct {
	Ino    uint64
	Offset uint64
	Type   uint32
	Name   string
}

// OpenOptions contains flags returned by Open/Opendir.
type OpenOptions struct {
	Flags uint32
}

// GetxattrReply is the reply for Getxattr.
type GetxattrReply struct {
	// If IsSize is true, Size contains the buffer size needed.
	// Otherwise, Value contains the xattr value.
	IsSize bool
	Size   uint32
	Value  []byte
}

// ListxattrReply is the reply for Listxattr.
type ListxattrReply struct {
	// If IsSize is true, Size contains the buffer size needed.
	// Otherwise, Names contains the nul-separated list of xattr names.
	IsSize bool
	Size   uint32
	Names  []byte
}

// FileSystem is the main interface that users implement to provide filesystem operations.
// All methods have default implementations that return ENOSYS.
// Users only need to implement the methods they care about.
type FileSystem interface {
	// Init initializes the filesystem. Called on first connection.
	// `capable` indicates features supported by the kernel.
	// Returns the features the filesystem wants to enable.
	Init(capable uint64) (uint64, error)

	// Destroy cleans up the filesystem.
	Destroy()

	// Lookup looks up a directory entry by name.
	Lookup(ctx Context, parent uint64, name string) (*Entry, error)

	// Forget decreases the lookup count for an inode.
	Forget(ctx Context, inode uint64, nlookup uint64)

	// BatchForget decreases lookup counts for multiple inodes.
	BatchForget(ctx Context, requests []ForgetRequest)

	// Getattr gets attributes for a file/directory.
	Getattr(ctx Context, inode uint64, handle *uint64) (*fuse.Attr, time.Duration, error)

	// Setattr sets attributes for a file/directory.
	Setattr(ctx Context, inode uint64, attr fuse.SetattrIn, handle *uint64, valid uint32) (*fuse.Attr, time.Duration, error)

	// Readlink reads a symbolic link.
	Readlink(ctx Context, inode uint64) ([]byte, error)

	// Symlink creates a symbolic link.
	Symlink(ctx Context, linkname string, parent uint64, name string) (*Entry, error)

	// Mknod creates a file node.
	Mknod(ctx Context, parent uint64, name string, mode uint32, rdev uint32, umask uint32) (*Entry, error)

	// Mkdir creates a directory.
	Mkdir(ctx Context, parent uint64, name string, mode uint32, umask uint32) (*Entry, error)

	// Unlink removes a file.
	Unlink(ctx Context, parent uint64, name string) error

	// Rmdir removes a directory.
	Rmdir(ctx Context, parent uint64, name string) error

	// Rename renames a file/directory.
	Rename(ctx Context, olddir uint64, oldname string, newdir uint64, newname string, flags uint32) error

	// Link creates a hard link.
	Link(ctx Context, inode uint64, newparent uint64, newname string) (*Entry, error)

	// Open opens a file.
	Open(ctx Context, inode uint64, killPriv bool, flags uint32) (*uint64, OpenOptions, error)

	// Create creates and opens a file.
	Create(ctx Context, parent uint64, name string, mode uint32, killPriv bool, flags uint32, umask uint32) (*Entry, *uint64, OpenOptions, error)

	// Read reads data from a file.
	Read(ctx Context, inode uint64, handle uint64, offset uint64, size uint32, flags uint32) ([]byte, error)

	// Write writes data to a file.
	Write(ctx Context, inode uint64, handle uint64, data []byte, offset uint64, flags uint32) (uint32, error)

	// Flush flushes a file.
	Flush(ctx Context, inode uint64, handle uint64, lockOwner uint64) error

	// Fsync synchronizes file contents.
	Fsync(ctx Context, inode uint64, datasync bool, handle uint64) error

	// Fallocate allocates space for a file.
	Fallocate(ctx Context, inode uint64, handle uint64, mode uint32, offset uint64, length uint64) error

	// Release releases an open file.
	Release(ctx Context, inode uint64, flags uint32, handle uint64, flush bool, flockRelease bool, lockOwner *uint64) error

	// Statfs gets filesystem statistics.
	Statfs(ctx Context, inode uint64) (*syscall.Statfs_t, error)

	// Setxattr sets an extended attribute.
	Setxattr(ctx Context, inode uint64, name string, value []byte, flags uint32) error

	// Getxattr gets an extended attribute.
	Getxattr(ctx Context, inode uint64, name string, size uint32) (*GetxattrReply, error)

	// Listxattr lists extended attribute names.
	Listxattr(ctx Context, inode uint64, size uint32) (*ListxattrReply, error)

	// Removexattr removes an extended attribute.
	Removexattr(ctx Context, inode uint64, name string) error

	// Opendir opens a directory.
	Opendir(ctx Context, inode uint64, flags uint32) (*uint64, OpenOptions, error)

	// Readdir reads directory entries.
	Readdir(ctx Context, inode uint64, handle uint64, offset uint64, size uint32) ([]DirEntry, error)

	// Readdirplus reads directory entries with attributes.
	Readdirplus(ctx Context, inode uint64, handle uint64, offset uint64, size uint32) ([]ReaddirplusEntry, error)

	// Releasedir releases an open directory.
	Releasedir(ctx Context, inode uint64, flags uint32, handle uint64) error

	// Fsyncdir synchronizes directory contents.
	Fsyncdir(ctx Context, inode uint64, datasync bool, handle uint64) error

	// Access checks file access permissions.
	Access(ctx Context, inode uint64, mask uint32) error

	// Lseek repositions read/write file offset.
	Lseek(ctx Context, inode uint64, handle uint64, offset uint64, whence uint32) (uint64, error)

	// CopyFileRange copies data between files.
	CopyFileRange(ctx Context, inodeIn uint64, handleIn uint64, offsetIn uint64,
		inodeOut uint64, handleOut uint64, offsetOut uint64, length uint64, flags uint64) (uint32, error)

	// Syncfs synchronizes the filesystem.
	Syncfs(ctx Context, inode uint64) error
}

// ForgetRequest represents a single forget request in BatchForget.
type ForgetRequest struct {
	Inode   uint64
	Nlookup uint64
}

// ReaddirplusEntry is a directory entry with full attributes for READDIRPLUS.
type ReaddirplusEntry struct {
	Entry Entry
	DirEntry
}

// RawReaddirplusFS is an optional interface that a FileSystem can implement
// to return raw READDIRPLUS wire-format bytes directly, bypassing the
// intermediate []ReaddirplusEntry serialization/deserialization.
// This is useful when the underlying filesystem already produces the correct
// FUSE wire format (e.g., wrapping go-fuse's DirEntryList.AddDirLookupEntry).
type RawReaddirplusFS interface {
	// RawReaddirplus returns the READDIRPLUS response as pre-serialized wire-format bytes.
	// The returned []byte must follow the FUSE READDIRPLUS format:
	//   [EntryOut + Dirent + name + padding] repeated for each entry.
	// If this method is implemented, it will be called instead of Readdirplus().
	RawReaddirplus(ctx Context, inode uint64, handle uint64, offset uint64, size uint32) ([]byte, error)
}

// BufferedReadFS is an optional interface that allows the server to pass
// the response buffer directly to the Read implementation, eliminating one
// copy operation. Instead of Read() returning a []byte that gets copied into
// the response buffer, ReadBuf() writes directly into the provided buffer.
type BufferedReadFS interface {
	// ReadBuf reads data from a file directly into the provided buffer.
	// Returns the number of bytes read. The buffer is the raw response area,
	// so data should be written starting at buf[0].
	ReadBuf(ctx Context, inode uint64, handle uint64, offset uint64, size uint32, flags uint32, buf []byte) (uint32, error)
}

// BufferedReaddirFS is an optional interface that allows the server to pass
// the response buffer directly to Readdir, avoiding the intermediate
// []DirEntry allocation and subsequent marshal step.
type BufferedReaddirFS interface {
	// ReaddirBuf writes directory entries directly into the provided buffer
	// in FUSE wire format. Returns the number of bytes written.
	ReaddirBuf(ctx Context, inode uint64, handle uint64, offset uint64, size uint32, buf []byte) (uint32, error)
}

// BufferedReaddirplusFS is an optional interface that allows the server to pass
// the response buffer directly to Readdirplus, avoiding the intermediate
// []ReaddirplusEntry allocation and the copy from RawReaddirplus's returned slice.
// The filesystem writes READDIRPLUS wire-format data directly into the provided buffer.
type BufferedReaddirplusFS interface {
	// ReaddirplusBuf writes READDIRPLUS entries directly into the provided buffer
	// in FUSE wire format (EntryOut + Dirent + name + padding per entry).
	// Returns the number of bytes written.
	ReaddirplusBuf(ctx Context, inode uint64, handle uint64, offset uint64, size uint32, buf []byte) (uint32, error)
}

// ZeroCopyReader allows reading data directly from the transport into a file.
type ZeroCopyReader interface {
	io.Reader
	// WriteTo writes data to the given writer
	io.WriterTo
}

// ZeroCopyWriter allows writing data directly from a file into the transport.
type ZeroCopyWriter interface {
	io.Writer
	// ReadFrom reads data from the given reader
	io.ReaderFrom
}
