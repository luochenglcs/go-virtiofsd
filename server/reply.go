// reply.go - FUSE reply utilities for the server package
// Optimized to use unsafe pointers for zero-copy serialization
package server

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/virtiofsd/go-virtiofsd/fuse"
	"github.com/virtiofsd/go-virtiofsd/logger"
)

// writeStructGeneric writes any fixed-size struct directly into the buffer using unsafe.
// This is the fastest path - no type switch, no interface boxing.
func writeStructGeneric[T any](dst []byte, src *T) int {
	sz := int(unsafe.Sizeof(*src))
	if len(dst) < sz {
		return 0
	}
	*(*T)(unsafe.Pointer(&dst[0])) = *src
	return sz
}

// writeStruct writes a struct directly into the buffer using unsafe pointer casting.
// This avoids the overhead of binary.Write + bytes.Buffer.
func writeStruct(dst []byte, src interface{}) int {
	switch v := src.(type) {
	case *fuse.OutHeader:
		return writeStructGeneric(dst, v)
	case *fuse.EntryOut:
		return writeStructGeneric(dst, v)
	case *fuse.AttrOut:
		return writeStructGeneric(dst, v)
	case *fuse.OpenOut:
		return writeStructGeneric(dst, v)
	case *fuse.WriteOut:
		return writeStructGeneric(dst, v)
	case *fuse.StatfsOut:
		return writeStructGeneric(dst, v)
	case *fuse.GetxattrOut:
		return writeStructGeneric(dst, v)
	case *fuse.LseekOut:
		return writeStructGeneric(dst, v)
	case *fuse.InitOut:
		return writeStructGeneric(dst, v)
	case *fuse.Dirent:
		return writeStructGeneric(dst, v)
	default:
		// Fallback: should not happen if we covered all types
		logger.Warnf("writeStruct: unknown type %T, using slow path", src)
		return 0
	}
}

// structSize returns the size of a struct
func structSize(v interface{}) int {
	switch v.(type) {
	case *fuse.OutHeader:
		return fuse.OutHeaderSize
	case *fuse.EntryOut:
		return int(unsafe.Sizeof(fuse.EntryOut{}))
	case *fuse.AttrOut:
		return int(unsafe.Sizeof(fuse.AttrOut{}))
	case *fuse.OpenOut:
		return int(unsafe.Sizeof(fuse.OpenOut{}))
	case *fuse.WriteOut:
		return int(unsafe.Sizeof(fuse.WriteOut{}))
	case *fuse.StatfsOut:
		return int(unsafe.Sizeof(fuse.StatfsOut{}))
	case *fuse.GetxattrOut:
		return int(unsafe.Sizeof(fuse.GetxattrOut{}))
	case *fuse.LseekOut:
		return int(unsafe.Sizeof(fuse.LseekOut{}))
	case *fuse.InitOut:
		return int(unsafe.Sizeof(fuse.InitOut{}))
	case *fuse.Dirent:
		return int(unsafe.Sizeof(fuse.Dirent{}))
	default:
		return 0
	}
}

func replyOk(unique uint64, out interface{}, data []byte, resp []byte) (int, error) {
	hdrSize := fuse.OutHeaderSize
	totalLen := hdrSize

	var outSize int
	if out != nil {
		outSize = structSize(out)
		totalLen += outSize
	}
	if data != nil {
		totalLen += len(data)
	}
	if totalLen > len(resp) {
		return 0, fmt.Errorf("response buffer too small: need %d have %d", totalLen, len(resp))
	}

	// Write header directly using unsafe pointer
	hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
	hdr.Len = uint32(totalLen)
	hdr.Error = 0
	hdr.Unique = unique

	off := hdrSize
	if out != nil {
		written := writeStruct(resp[off:], out)
		if written == 0 {
			return 0, fmt.Errorf("failed to write output struct")
		}
		off += written
	}
	if data != nil {
		copy(resp[off:], data)
	}
	logger.Debugf("replyOk: unique=%d len=%d dataLen=%d", unique, totalLen, len(data))
	return totalLen, nil
}

// replyOkTyped is a generic version that avoids interface{} boxing overhead
// for the output struct. Use this on hot paths (Lookup, Getattr, etc.).
func replyOkTyped[T any](unique uint64, out *T, data []byte, resp []byte) (int, error) {
	hdrSize := fuse.OutHeaderSize
	outSize := int(unsafe.Sizeof(*out))
	totalLen := hdrSize + outSize + len(data)

	if totalLen > len(resp) {
		return 0, fmt.Errorf("response buffer too small: need %d have %d", totalLen, len(resp))
	}

	// Write header
	hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
	hdr.Len = uint32(totalLen)
	hdr.Error = 0
	hdr.Unique = unique

	// Write struct directly
	*(*T)(unsafe.Pointer(&resp[hdrSize])) = *out
	off := hdrSize + outSize

	if len(data) > 0 {
		copy(resp[off:], data)
	}
	return totalLen, nil
}

// replyOkData is a fast path for responses that only contain data (no struct).
// Used by Read, Readlink, Getxattr value, etc.
func replyOkData(unique uint64, data []byte, resp []byte) (int, error) {
	hdrSize := fuse.OutHeaderSize
	totalLen := hdrSize + len(data)

	if totalLen > len(resp) {
		return 0, fmt.Errorf("response buffer too small: need %d have %d", totalLen, len(resp))
	}

	hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
	hdr.Len = uint32(totalLen)
	hdr.Error = 0
	hdr.Unique = unique

	if len(data) > 0 {
		copy(resp[hdrSize:], data)
	}
	return totalLen, nil
}

func replyOkTwo(unique uint64, out1, out2 interface{}, resp []byte) (int, error) {
	out1Size := structSize(out1)
	out2Size := structSize(out2)
	totalLen := fuse.OutHeaderSize + out1Size + out2Size
	if totalLen > len(resp) {
		return 0, fmt.Errorf("response buffer too small")
	}

	// Write header directly
	hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
	hdr.Len = uint32(totalLen)
	hdr.Error = 0
	hdr.Unique = unique

	// Write out1
	off := fuse.OutHeaderSize
	written := writeStruct(resp[off:], out1)
	if written == 0 {
		return 0, fmt.Errorf("failed to write out1")
	}
	off += written

	// Write out2
	written = writeStruct(resp[off:], out2)
	if written == 0 {
		return 0, fmt.Errorf("failed to write out2")
	}

	logger.Debugf("replyOkTwo: unique=%d len=%d", unique, totalLen)
	return totalLen, nil
}

func replyError(err error, unique uint64, resp []byte) (int, error) {
	errno := int32(-int32(syscall.EIO))
	if e, ok := err.(syscall.Errno); ok {
		errno = -int32(e)
	}
	if fuse.OutHeaderSize > len(resp) {
		return 0, fmt.Errorf("response buffer too small")
	}

	// Write header directly using unsafe pointer
	hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
	hdr.Len = uint32(fuse.OutHeaderSize)
	hdr.Error = errno
	hdr.Unique = unique

	logger.Debugf("replyError: unique=%d errno=%d (%v)", unique, -errno, err)
	return fuse.OutHeaderSize, nil
}
