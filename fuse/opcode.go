// Package fuse defines the FUSE protocol data structures and constants
// used for communication between the virtio-fs device and the guest kernel.
package fuse

import (
	"encoding/binary"
	"unsafe"
)

// FUSE protocol version
const (
	KernelVersion         = 7
	KernelMinorVersion    = 38
	MinKernelMinorVersion = 27
)

// Root inode ID
const RootID uint64 = 1

// InHeader size
const InHeaderSize = int(unsafe.Sizeof(InHeader{}))

// OutHeader size
const OutHeaderSize = int(unsafe.Sizeof(OutHeader{}))

// Buffer size constants
const (
	FuseBufferHeaderSize = 0x1000
	MaxBufferSize        = 1 << 20
	FuseMinReadBuffer    = 8192
)

// Setattr valid flags
const (
	FattrMode        uint32 = 1 << 0
	FattrUID         uint32 = 1 << 1
	FattrGID         uint32 = 1 << 2
	FattrSize        uint32 = 1 << 3
	FattrAtime       uint32 = 1 << 4
	FattrMtime       uint32 = 1 << 5
	FattrFH          uint32 = 1 << 6
	FattrAtimeNow    uint32 = 1 << 7
	FattrMtimeNow    uint32 = 1 << 8
	FattrLockOwner   uint32 = 1 << 9
	FattrCtime       uint32 = 1 << 10
	FattrKillSuidgid uint32 = 1 << 11
)

// Open response flags
const (
	FopenDirectIO             uint32 = 1 << 0
	FopenKeepCache            uint32 = 1 << 1
	FopenNonseekable          uint32 = 1 << 2
	FopenCacheDir             uint32 = 1 << 3
	FopenStream               uint32 = 1 << 4
	FopenNoflush              uint32 = 1 << 5
	FopenParallelDirectWrites uint32 = 1 << 6
)

// Init flags (capabilities)
const (
	FuseAsyncRead         uint64 = 1 << 0
	FusePosixLocks        uint64 = 1 << 1
	FuseFileOps           uint64 = 1 << 2
	FuseAtomicOTrunc      uint64 = 1 << 3
	FuseExportSupport     uint64 = 1 << 4
	FuseBigWrites         uint64 = 1 << 5
	FuseDontMask          uint64 = 1 << 6
	FuseSpliceWrite       uint64 = 1 << 7
	FuseSpliceMove        uint64 = 1 << 8
	FuseSpliceRead        uint64 = 1 << 9
	FuseFlockLocks        uint64 = 1 << 10
	FuseHasIoctlDir       uint64 = 1 << 11
	FuseAutoInvalData     uint64 = 1 << 12
	FuseDoReaddirplus     uint64 = 1 << 13
	FuseReaddirplusAuto   uint64 = 1 << 14
	FuseAsyncDIO          uint64 = 1 << 15
	FuseWritebackCache    uint64 = 1 << 16
	FuseNoOpenSupport     uint64 = 1 << 17
	FuseParallelDirops    uint64 = 1 << 18
	FuseHandleKillpriv    uint64 = 1 << 19
	FusePosixACL          uint64 = 1 << 20
	FuseAbortError        uint64 = 1 << 21
	FuseMaxPages          uint64 = 1 << 22
	FuseCacheSymlinks     uint64 = 1 << 23
	FuseNoOpendirSupport  uint64 = 1 << 24
	FuseExplicitInvalData uint64 = 1 << 25
	FuseMapAlignment      uint64 = 1 << 26
	FuseSubmounts         uint64 = 1 << 27
	FuseHandleKillprivV2  uint64 = 1 << 28
	FuseSetxattrExt       uint64 = 1 << 29
	FuseInitExt           uint64 = 1 << 30
	FuseInitReserved      uint64 = 1 << 31
	FuseSecurityCtx       uint64 = 1 << 32
	FuseHasInodeDAX       uint64 = 1 << 33
	FuseCreateSuppGroup   uint64 = 1 << 34
	FuseDirectIOAllowMmap uint64 = 1 << 36
	FuseAllowIdmap        uint64 = 1 << 40
)

// Release flags
const (
	ReleaseFlush       uint32 = 1 << 0
	ReleaseFlockUnlock uint32 = 1 << 1
)

// Getattr flags
const GetattrFH uint32 = 1 << 0

// Write flags
const (
	WriteCache     uint32 = 1 << 0
	WriteLockowner uint32 = 1 << 1
	WriteKillPriv  uint32 = 1 << 2
)

// Read flags
const ReadLockowner uint32 = 1 << 1

// Fsync flags
const FsyncFdatasync uint32 = 1 << 0

// Open flags
const OpenKillSuidgid uint32 = 1 << 0

// Opcode represents FUSE operation codes
type Opcode uint32

const (
	OpLookup        Opcode = 1
	OpForget        Opcode = 2
	OpGetattr       Opcode = 3
	OpSetattr       Opcode = 4
	OpReadlink      Opcode = 5
	OpSymlink       Opcode = 6
	OpMknod         Opcode = 8
	OpMkdir         Opcode = 9
	OpUnlink        Opcode = 10
	OpRmdir         Opcode = 11
	OpRename        Opcode = 12
	OpLink          Opcode = 13
	OpOpen          Opcode = 14
	OpRead          Opcode = 15
	OpWrite         Opcode = 16
	OpStatfs        Opcode = 17
	OpRelease       Opcode = 18
	OpFsync         Opcode = 20
	OpSetxattr      Opcode = 21
	OpGetxattr      Opcode = 22
	OpListxattr     Opcode = 23
	OpRemovexattr   Opcode = 24
	OpFlush         Opcode = 25
	OpInit          Opcode = 26
	OpOpendir       Opcode = 27
	OpReaddir       Opcode = 28
	OpReleasedir    Opcode = 29
	OpFsyncdir      Opcode = 30
	OpGetlk         Opcode = 31
	OpSetlk         Opcode = 32
	OpSetlkw        Opcode = 33
	OpAccess        Opcode = 34
	OpCreate        Opcode = 35
	OpInterrupt     Opcode = 36
	OpBmap          Opcode = 37
	OpDestroy       Opcode = 38
	OpIoctl         Opcode = 39
	OpPoll          Opcode = 40
	OpNotifyReply   Opcode = 41
	OpBatchForget   Opcode = 42
	OpFallocate     Opcode = 43
	OpReaddirplus   Opcode = 44
	OpRename2       Opcode = 45
	OpLseek         Opcode = 46
	OpCopyFileRange Opcode = 47
	OpSetupMapping  Opcode = 48
	OpRemoveMapping Opcode = 49
	OpSyncfs        Opcode = 50
	OpTmpFile       Opcode = 51
)

// String returns the string representation of an opcode
func (op Opcode) String() string {
	switch op {
	case OpLookup:
		return "LOOKUP"
	case OpForget:
		return "FORGET"
	case OpGetattr:
		return "GETATTR"
	case OpSetattr:
		return "SETATTR"
	case OpReadlink:
		return "READLINK"
	case OpSymlink:
		return "SYMLINK"
	case OpMknod:
		return "MKNOD"
	case OpMkdir:
		return "MKDIR"
	case OpUnlink:
		return "UNLINK"
	case OpRmdir:
		return "RMDIR"
	case OpRename:
		return "RENAME"
	case OpLink:
		return "LINK"
	case OpOpen:
		return "OPEN"
	case OpRead:
		return "READ"
	case OpWrite:
		return "WRITE"
	case OpStatfs:
		return "STATFS"
	case OpRelease:
		return "RELEASE"
	case OpFsync:
		return "FSYNC"
	case OpSetxattr:
		return "SETXATTR"
	case OpGetxattr:
		return "GETXATTR"
	case OpListxattr:
		return "LISTXATTR"
	case OpRemovexattr:
		return "REMOVEXATTR"
	case OpFlush:
		return "FLUSH"
	case OpInit:
		return "INIT"
	case OpOpendir:
		return "OPENDIR"
	case OpReaddir:
		return "READDIR"
	case OpReleasedir:
		return "RELEASEDIR"
	case OpFsyncdir:
		return "FSYNCDIR"
	case OpGetlk:
		return "GETLK"
	case OpSetlk:
		return "SETLK"
	case OpSetlkw:
		return "SETLKW"
	case OpAccess:
		return "ACCESS"
	case OpCreate:
		return "CREATE"
	case OpInterrupt:
		return "INTERRUPT"
	case OpBmap:
		return "BMAP"
	case OpDestroy:
		return "DESTROY"
	case OpIoctl:
		return "IOCTL"
	case OpPoll:
		return "POLL"
	case OpNotifyReply:
		return "NOTIFY_REPLY"
	case OpBatchForget:
		return "BATCH_FORGET"
	case OpFallocate:
		return "FALLOCATE"
	case OpReaddirplus:
		return "READDIRPLUS"
	case OpRename2:
		return "RENAME2"
	case OpLseek:
		return "LSEEK"
	case OpCopyFileRange:
		return "COPY_FILE_RANGE"
	case OpSetupMapping:
		return "SETUPMAPPING"
	case OpRemoveMapping:
		return "REMOVEMAPPING"
	case OpSyncfs:
		return "SYNCFS"
	case OpTmpFile:
		return "TMPFILE"
	default:
		return "UNKNOWN"
	}
}

// ByteOrder is the byte order used for FUSE protocol messages (native endian on Linux)
var ByteOrder = binary.LittleEndian
