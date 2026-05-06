// Package fuse defines the FUSE protocol wire-format structures.
// These structures are binary-compatible with the Linux kernel FUSE interface.
package fuse

// InHeader is the header for every FUSE request from the kernel.
type InHeader struct {
	Len         uint32
	Opcode      uint32
	Unique      uint64
	Nodeid      uint64
	UID         uint32
	GID         uint32
	Pid         uint32
	TotalExtlen uint16 // length of extensions in 8-byte units
	Padding     uint16
}

// OutHeader is the header for every FUSE response to the kernel.
type OutHeader struct {
	Len    uint32
	Error  int32
	Unique uint64
}

// Attr represents file/directory attributes in the FUSE protocol.
type Attr struct {
	Ino       uint64
	Size      uint64
	Blocks    uint64
	Atime     uint64
	Mtime     uint64
	Ctime     uint64
	AtimeNsec uint32
	MtimeNsec uint32
	CtimeNsec uint32
	Mode      uint32
	Nlink     uint32
	UID       uint32
	GID       uint32
	Rdev      uint32
	Blksize   uint32
	Flags     uint32
}

// EntryOut is the response for LOOKUP, CREATE, MKNOD, MKDIR, SYMLINK, LINK operations.
type EntryOut struct {
	Nodeid         uint64
	Generation     uint64
	EntryValid     uint64
	AttrValid      uint64
	EntryValidNsec uint32
	AttrValidNsec  uint32
	Attr           Attr
}

// ForgetIn is the request body for FORGET.
type ForgetIn struct {
	Nlookup uint64
}

// ForgetOne is used in BATCH_FORGET.
type ForgetOne struct {
	Nodeid  uint64
	Nlookup uint64
}

// BatchForgetIn is the request body for BATCH_FORGET.
type BatchForgetIn struct {
	Count uint32
	Dummy uint32
}

// GetattrIn is the request body for GETATTR.
type GetattrIn struct {
	Flags uint32
	Dummy uint32
	Fh    uint64
}

// AttrOut is the response for GETATTR and SETATTR.
type AttrOut struct {
	AttrValid     uint64
	AttrValidNsec uint32
	Dummy         uint32
	Attr          Attr
}

// MknodIn is the request body for MKNOD.
type MknodIn struct {
	Mode    uint32
	Rdev    uint32
	Umask   uint32
	Padding uint32
}

// MkdirIn is the request body for MKDIR.
type MkdirIn struct {
	Mode  uint32
	Umask uint32
}

// RenameIn is the request body for RENAME.
type RenameIn struct {
	Newdir uint64
}

// Rename2In is the request body for RENAME2.
type Rename2In struct {
	Newdir  uint64
	Flags   uint32
	Padding uint32
}

// LinkIn is the request body for LINK.
type LinkIn struct {
	Oldnodeid uint64
}

// SetattrIn is the request body for SETATTR.
type SetattrIn struct {
	Valid     uint32
	Padding   uint32
	Fh        uint64
	Size      uint64
	LockOwner uint64
	Atime     uint64
	Mtime     uint64
	Ctime     uint64
	AtimeNsec uint32
	MtimeNsec uint32
	CtimeNsec uint32
	Mode      uint32
	Unused4   uint32
	UID       uint32
	GID       uint32
	Unused5   uint32
}

// OpenIn is the request body for OPEN and OPENDIR.
type OpenIn struct {
	Flags     uint32
	OpenFlags uint32
}

// CreateIn is the request body for CREATE.
type CreateIn struct {
	Flags     uint32
	Mode      uint32
	Umask     uint32
	OpenFlags uint32
}

// OpenOut is the response for OPEN, OPENDIR, and CREATE.
type OpenOut struct {
	Fh        uint64
	OpenFlags uint32
	Padding   uint32
}

// ReleaseIn is the request body for RELEASE and RELEASEDIR.
type ReleaseIn struct {
	Fh           uint64
	Flags        uint32
	ReleaseFlags uint32
	LockOwner    uint64
}

// FlushIn is the request body for FLUSH.
type FlushIn struct {
	Fh        uint64
	Unused    uint32
	Padding   uint32
	LockOwner uint64
}

// ReadIn is the request body for READ and READDIR.
type ReadIn struct {
	Fh        uint64
	Offset    uint64
	Size      uint32
	ReadFlags uint32
	LockOwner uint64
	Flags     uint32
	Padding   uint32
}

// WriteIn is the request body for WRITE.
type WriteIn struct {
	Fh         uint64
	Offset     uint64
	Size       uint32
	WriteFlags uint32
	LockOwner  uint64
	Flags      uint32
	Padding    uint32
}

// WriteOut is the response for WRITE.
type WriteOut struct {
	Size    uint32
	Padding uint32
}

// Kstatfs represents filesystem statistics.
type Kstatfs struct {
	Blocks  uint64
	Bfree   uint64
	Bavail  uint64
	Files   uint64
	Ffree   uint64
	Bsize   uint32
	Namelen uint32
	Frsize  uint32
	Padding uint32
	Spare   [6]uint32
}

// StatfsOut is the response for STATFS.
type StatfsOut struct {
	St Kstatfs
}

// FsyncIn is the request body for FSYNC and FSYNCDIR.
type FsyncIn struct {
	Fh         uint64
	FsyncFlags uint32
	Padding    uint32
}

// SetxattrIn is the request body for SETXATTR.
type SetxattrIn struct {
	Size          uint32
	Flags         uint32
	SetxattrFlags uint32
	Padding       uint32
}

// GetxattrIn is the request body for GETXATTR and LISTXATTR.
type GetxattrIn struct {
	Size    uint32
	Padding uint32
}

// GetxattrOut is the response for GETXATTR and LISTXATTR when size==0.
type GetxattrOut struct {
	Size    uint32
	Padding uint32
}

// LkIn is the request body for GETLK, SETLK, SETLKW.
type LkIn struct {
	Fh      uint64
	Owner   uint64
	Lk      FileLock
	LkFlags uint32
	Padding uint32
}

// LkOut is the response for GETLK.
type LkOut struct {
	Lk FileLock
}

// FileLock represents a POSIX file lock.
type FileLock struct {
	Start uint64
	End   uint64
	Type  uint32
	Pid   uint32
}

// AccessIn is the request body for ACCESS.
type AccessIn struct {
	Mask    uint32
	Padding uint32
}

// InitIn is the request body for INIT (compatible part).
type InitIn struct {
	Major        uint32
	Minor        uint32
	MaxReadahead uint32
	Flags        uint32
}

// InitInExt is the extended part of INIT request.
type InitInExt struct {
	Flags2 uint32
	Unused [11]uint32
}

// InitOut is the response for INIT.
type InitOut struct {
	Major               uint32
	Minor               uint32
	MaxReadahead        uint32
	Flags               uint32
	MaxBackground       uint16
	CongestionThreshold uint16
	MaxWrite            uint32
	TimeGran            uint32
	MaxPages            uint16
	MapAlignment        uint16
	Flags2              uint32
	Unused              [7]uint32
}

// FallocateIn is the request body for FALLOCATE.
type FallocateIn struct {
	Fh      uint64
	Offset  uint64
	Length  uint64
	Mode    uint32
	Padding uint32
}

// LseekIn is the request body for LSEEK.
type LseekIn struct {
	Fh      uint64
	Offset  uint64
	Whence  uint32
	Padding uint32
}

// LseekOut is the response for LSEEK.
type LseekOut struct {
	Offset uint64
}

// CopyFileRangeIn is the request body for COPY_FILE_RANGE.
type CopyFileRangeIn struct {
	FhIn      uint64
	OffIn     uint64
	NodeidOut uint64
	FhOut     uint64
	OffOut    uint64
	Len       uint64
	Flags     uint64
}

// Dirent represents a directory entry in READDIR response.
type Dirent struct {
	Ino     uint64
	Off     uint64
	Namelen uint32
	Type    uint32
	// followed by name bytes
}

// Direntplus represents a directory entry in READDIRPLUS response.
type Direntplus struct {
	EntryOut EntryOut
	Dirent   Dirent
}

// InterruptIn is the request body for INTERRUPT.
type InterruptIn struct {
	Unique uint64
}

// SyncfsIn is the request body for SYNCFS.
type SyncfsIn struct {
	Padding uint64
}
