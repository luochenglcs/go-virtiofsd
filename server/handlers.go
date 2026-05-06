package server

import (
	"bytes"
	"syscall"
	"unsafe"

	"github.com/virtiofsd/go-virtiofsd/filesystem"
	"github.com/virtiofsd/go-virtiofsd/fuse"
)

func (s *Server) doLookup(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	e, err := s.fs.Lookup(ctx, h.Nodeid, cstring(body))
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	eo := e.ToEntryOut()
	return replyOkTyped(h.Unique, &eo, nil, resp)
}
func (s *Server) doForget(ctx filesystem.Context, h fuse.InHeader, body []byte) (int, error) {
	in := readStructUnsafe[fuse.ForgetIn](body)
	s.fs.Forget(ctx, h.Nodeid, in.Nlookup)
	return 0, nil
}
func (s *Server) doBatchForget(ctx filesystem.Context, h fuse.InHeader, body []byte) (int, error) {
	in := readStructUnsafe[fuse.BatchForgetIn](body)
	sz := int(unsafe.Sizeof(fuse.ForgetOne{}))
	off := int(unsafe.Sizeof(in))
	// Pre-allocate with exact count to avoid append overhead
	count := int(in.Count)
	if (len(body)-off)/sz < count {
		count = (len(body) - off) / sz
	}
	r := make([]filesystem.ForgetRequest, count)
	for i := 0; i < count; i++ {
		o := readStructUnsafe[fuse.ForgetOne](body[off:])
		r[i] = filesystem.ForgetRequest{Inode: o.Nodeid, Nlookup: o.Nlookup}
		off += sz
	}
	s.fs.BatchForget(ctx, r)
	return 0, nil
}
func (s *Server) doGetattr(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.GetattrIn](body)
	var fh *uint64
	if in.Flags&fuse.GetattrFH != 0 {
		v := in.Fh
		fh = &v
	}
	a, t, err := s.fs.Getattr(ctx, h.Nodeid, fh)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	out := fuse.AttrOut{AttrValid: uint64(t.Seconds()), AttrValidNsec: uint32(t.Nanoseconds() % 1e9), Attr: *a}
	return replyOkTyped(h.Unique, &out, nil, resp)
}
func (s *Server) doSetattr(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.SetattrIn](body)
	var fh *uint64
	if in.Valid&fuse.FattrFH != 0 {
		v := in.Fh
		fh = &v
	}
	a, t, err := s.fs.Setattr(ctx, h.Nodeid, in, fh, in.Valid)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	out := fuse.AttrOut{AttrValid: uint64(t.Seconds()), AttrValidNsec: uint32(t.Nanoseconds() % 1e9), Attr: *a}
	return replyOkTyped(h.Unique, &out, nil, resp)
}
func (s *Server) doReadlink(ctx filesystem.Context, h fuse.InHeader, resp []byte) (int, error) {
	l, err := s.fs.Readlink(ctx, h.Nodeid)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOkData(h.Unique, l, resp)
}
func (s *Server) doSymlink(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	p := bytes.SplitN(body, []byte{0}, 3)
	if len(p) < 2 {
		return replyError(syscall.EINVAL, h.Unique, resp)
	}
	e, err := s.fs.Symlink(ctx, string(p[1]), h.Nodeid, string(p[0]))
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	eo := e.ToEntryOut()
	return replyOk(h.Unique, &eo, nil, resp)
}
func (s *Server) doMknod(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.MknodIn](body)
	sz := int(unsafe.Sizeof(in))
	e, err := s.fs.Mknod(ctx, h.Nodeid, cstring(body[sz:]), in.Mode, in.Rdev, in.Umask)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	eo := e.ToEntryOut()
	return replyOk(h.Unique, &eo, nil, resp)
}
func (s *Server) doMkdir(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.MkdirIn](body)
	sz := int(unsafe.Sizeof(in))
	e, err := s.fs.Mkdir(ctx, h.Nodeid, cstring(body[sz:]), in.Mode, in.Umask)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	eo := e.ToEntryOut()
	return replyOk(h.Unique, &eo, nil, resp)
}
func (s *Server) doNameOp(ctx filesystem.Context, h fuse.InHeader, body, resp []byte, fn func(filesystem.Context, uint64, string) error) (int, error) {
	if err := fn(ctx, h.Nodeid, cstring(body)); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}
func (s *Server) doRename(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.RenameIn](body)
	sz := int(unsafe.Sizeof(in))
	p := bytes.SplitN(body[sz:], []byte{0}, 3)
	if len(p) < 2 {
		return replyError(syscall.EINVAL, h.Unique, resp)
	}
	if err := s.fs.Rename(ctx, h.Nodeid, string(p[0]), in.Newdir, string(p[1]), 0); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}
func (s *Server) doRename2(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.Rename2In](body)
	sz := int(unsafe.Sizeof(in))
	p := bytes.SplitN(body[sz:], []byte{0}, 3)
	if len(p) < 2 {
		return replyError(syscall.EINVAL, h.Unique, resp)
	}
	if err := s.fs.Rename(ctx, h.Nodeid, string(p[0]), in.Newdir, string(p[1]), in.Flags); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}
func (s *Server) doLink(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.LinkIn](body)
	sz := int(unsafe.Sizeof(in))
	e, err := s.fs.Link(ctx, in.Oldnodeid, h.Nodeid, cstring(body[sz:]))
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	eo := e.ToEntryOut()
	return replyOk(h.Unique, &eo, nil, resp)
}
func (s *Server) doOpen(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.OpenIn](body)
	handle, opts, err := s.fs.Open(ctx, h.Nodeid, in.OpenFlags&fuse.OpenKillSuidgid != 0, in.Flags)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	out := fuse.OpenOut{OpenFlags: opts.Flags}
	if handle != nil {
		out.Fh = *handle
	}
	return replyOk(h.Unique, &out, nil, resp)
}
func (s *Server) doCreate(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.CreateIn](body)
	sz := int(unsafe.Sizeof(in))
	e, fh, opts, err := s.fs.Create(ctx, h.Nodeid, cstring(body[sz:]), in.Mode, in.OpenFlags&fuse.OpenKillSuidgid != 0, in.Flags, in.Umask)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	eo := e.ToEntryOut()
	oo := fuse.OpenOut{OpenFlags: opts.Flags}
	if fh != nil {
		oo.Fh = *fh
	}
	return replyOkTwo(h.Unique, &eo, &oo, resp)
}
func (s *Server) doRead(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.ReadIn](body)

	// Fast path: if the filesystem supports BufferedReadFS, write directly
	// into the response buffer to eliminate an intermediate copy.
	if bufFS, ok := s.fs.(filesystem.BufferedReadFS); ok {
		hdrSize := fuse.OutHeaderSize
		availBuf := resp[hdrSize:]
		if uint32(len(availBuf)) < in.Size {
			// Shouldn't happen, but fall through to normal path
			goto normalRead
		}
		n, err := bufFS.ReadBuf(ctx, h.Nodeid, in.Fh, in.Offset, in.Size, in.Flags, availBuf[:in.Size])
		if err != nil {
			return replyError(err, h.Unique, resp)
		}
		// Write header directly - data is already in resp[hdrSize:]
		totalLen := hdrSize + int(n)
		hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
		hdr.Len = uint32(totalLen)
		hdr.Error = 0
		hdr.Unique = h.Unique
		return totalLen, nil
	}

normalRead:
	d, err := s.fs.Read(ctx, h.Nodeid, in.Fh, in.Offset, in.Size, in.Flags)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOkData(h.Unique, d, resp)
}
func (s *Server) doWrite(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.WriteIn](body)
	sz := int(unsafe.Sizeof(in))
	d := body[sz:]
	if uint32(len(d)) > in.Size {
		d = d[:in.Size]
	}
	c, err := s.fs.Write(ctx, h.Nodeid, in.Fh, d, in.Offset, in.Flags)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, &fuse.WriteOut{Size: c}, nil, resp)
}

func (s *Server) doStatfs(ctx filesystem.Context, h fuse.InHeader, resp []byte) (int, error) {
	st, err := s.fs.Statfs(ctx, h.Nodeid)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	out := fuse.StatfsOut{
		St: fuse.Kstatfs{
			Blocks:  st.Blocks,
			Bfree:   st.Bfree,
			Bavail:  st.Bavail,
			Files:   st.Files,
			Ffree:   st.Ffree,
			Bsize:   uint32(st.Bsize),
			Namelen: uint32(st.Namelen),
			Frsize:  uint32(st.Frsize),
		},
	}
	return replyOk(h.Unique, &out, nil, resp)
}

func (s *Server) doRelease(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.ReleaseIn](body)
	flush := in.ReleaseFlags&fuse.ReleaseFlush != 0
	flock := in.ReleaseFlags&fuse.ReleaseFlockUnlock != 0
	var lo *uint64
	if in.LockOwner != 0 {
		v := in.LockOwner
		lo = &v
	}
	if err := s.fs.Release(ctx, h.Nodeid, in.Flags, in.Fh, flush, flock, lo); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

func (s *Server) doFsync(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.FsyncIn](body)
	datasync := in.FsyncFlags&fuse.FsyncFdatasync != 0
	if err := s.fs.Fsync(ctx, h.Nodeid, datasync, in.Fh); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

func (s *Server) doSetxattr(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.SetxattrIn](body)
	sz := int(unsafe.Sizeof(in))
	rest := body[sz:]
	idx := bytes.IndexByte(rest, 0)
	if idx < 0 {
		return replyError(syscall.EINVAL, h.Unique, resp)
	}
	name := string(rest[:idx])
	value := rest[idx+1:]
	if uint32(len(value)) > in.Size {
		value = value[:in.Size]
	}
	if err := s.fs.Setxattr(ctx, h.Nodeid, name, value, in.Flags); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

func (s *Server) doGetxattr(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.GetxattrIn](body)
	sz := int(unsafe.Sizeof(in))
	name := cstring(body[sz:])
	reply, err := s.fs.Getxattr(ctx, h.Nodeid, name, in.Size)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	if reply.IsSize {
		out := fuse.GetxattrOut{Size: reply.Size}
		return replyOk(h.Unique, &out, nil, resp)
	}
	return replyOk(h.Unique, nil, reply.Value, resp)
}

func (s *Server) doListxattr(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.GetxattrIn](body)
	reply, err := s.fs.Listxattr(ctx, h.Nodeid, in.Size)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	if reply.IsSize {
		out := fuse.GetxattrOut{Size: reply.Size}
		return replyOk(h.Unique, &out, nil, resp)
	}
	return replyOk(h.Unique, nil, reply.Names, resp)
}

func (s *Server) doRemovexattr(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	name := cstring(body)
	if err := s.fs.Removexattr(ctx, h.Nodeid, name); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

func (s *Server) doFlush(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.FlushIn](body)
	if err := s.fs.Flush(ctx, h.Nodeid, in.Fh, in.LockOwner); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

func (s *Server) doOpendir(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.OpenIn](body)
	handle, opts, err := s.fs.Opendir(ctx, h.Nodeid, in.Flags)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	out := fuse.OpenOut{OpenFlags: opts.Flags}
	if handle != nil {
		out.Fh = *handle
	}
	return replyOk(h.Unique, &out, nil, resp)
}

func (s *Server) doReaddir(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.ReadIn](body)

	// Fast path: if the filesystem supports BufferedReaddirFS, write directly
	// into the response buffer to eliminate intermediate allocation and copy.
	if bufFS, ok := s.fs.(filesystem.BufferedReaddirFS); ok {
		hdrSize := fuse.OutHeaderSize
		availBuf := resp[hdrSize:]
		if uint32(len(availBuf)) >= in.Size {
			n, err := bufFS.ReaddirBuf(ctx, h.Nodeid, in.Fh, in.Offset, in.Size, availBuf[:in.Size])
			if err != nil {
				return replyError(err, h.Unique, resp)
			}
			totalLen := hdrSize + int(n)
			hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
			hdr.Len = uint32(totalLen)
			hdr.Error = 0
			hdr.Unique = h.Unique
			return totalLen, nil
		}
	}

	entries, err := s.fs.Readdir(ctx, h.Nodeid, in.Fh, in.Offset, in.Size)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	// Marshal directly into resp buffer after the header
	hdrSize := fuse.OutHeaderSize
	availBuf := resp[hdrSize:]
	maxWrite := int(in.Size)
	if maxWrite > len(availBuf) {
		maxWrite = len(availBuf)
	}
	n := marshalDirentsBuf(entries, availBuf[:maxWrite])
	totalLen := hdrSize + n
	hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
	hdr.Len = uint32(totalLen)
	hdr.Error = 0
	hdr.Unique = h.Unique
	return totalLen, nil
}

func (s *Server) doReaddirplus(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.ReadIn](body)

	// Fastest path: if the filesystem supports BufferedReaddirplusFS, write directly
	// into the response buffer to eliminate all intermediate allocation and copy.
	if bufFS, ok := s.fs.(filesystem.BufferedReaddirplusFS); ok {
		hdrSize := fuse.OutHeaderSize
		availBuf := resp[hdrSize:]
		if uint32(len(availBuf)) >= in.Size {
			n, err := bufFS.ReaddirplusBuf(ctx, h.Nodeid, in.Fh, in.Offset, in.Size, availBuf[:in.Size])
			if err != nil {
				return replyError(err, h.Unique, resp)
			}
			totalLen := hdrSize + int(n)
			hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
			hdr.Len = uint32(totalLen)
			hdr.Error = 0
			hdr.Unique = h.Unique
			return totalLen, nil
		}
	}

	// Fast path: RawReaddirplusFS returns pre-serialized bytes (one copy into resp).
	if rawFS, ok := s.fs.(filesystem.RawReaddirplusFS); ok {
		data, err := rawFS.RawReaddirplus(ctx, h.Nodeid, in.Fh, in.Offset, in.Size)
		if err != nil {
			return replyError(err, h.Unique, resp)
		}
		return replyOkData(h.Unique, data, resp)
	}

	entries, err := s.fs.Readdirplus(ctx, h.Nodeid, in.Fh, in.Offset, in.Size)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	// Marshal directly into resp buffer after the header
	hdrSize := fuse.OutHeaderSize
	availBuf := resp[hdrSize:]
	maxWrite := int(in.Size)
	if maxWrite > len(availBuf) {
		maxWrite = len(availBuf)
	}
	n := marshalDirentsPlusBuf(entries, availBuf[:maxWrite])
	totalLen := hdrSize + n
	hdr := (*fuse.OutHeader)(unsafe.Pointer(&resp[0]))
	hdr.Len = uint32(totalLen)
	hdr.Error = 0
	hdr.Unique = h.Unique
	return totalLen, nil
}

func (s *Server) doReleasedir(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.ReleaseIn](body)
	if err := s.fs.Releasedir(ctx, h.Nodeid, in.Flags, in.Fh); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

func (s *Server) doFsyncdir(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.FsyncIn](body)
	datasync := in.FsyncFlags&fuse.FsyncFdatasync != 0
	if err := s.fs.Fsyncdir(ctx, h.Nodeid, datasync, in.Fh); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

func (s *Server) doAccess(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.AccessIn](body)
	if err := s.fs.Access(ctx, h.Nodeid, in.Mask); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

func (s *Server) doFallocate(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.FallocateIn](body)
	if err := s.fs.Fallocate(ctx, h.Nodeid, in.Fh, in.Mode, in.Offset, in.Length); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

func (s *Server) doLseek(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.LseekIn](body)
	off, err := s.fs.Lseek(ctx, h.Nodeid, in.Fh, in.Offset, in.Whence)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	out := fuse.LseekOut{Offset: off}
	return replyOk(h.Unique, &out, nil, resp)
}

func (s *Server) doCopyFileRange(ctx filesystem.Context, h fuse.InHeader, body, resp []byte) (int, error) {
	in := readStructUnsafe[fuse.CopyFileRangeIn](body)
	n, err := s.fs.CopyFileRange(ctx, h.Nodeid, in.FhIn, in.OffIn, in.NodeidOut, in.FhOut, in.OffOut, in.Len, in.Flags)
	if err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, &fuse.WriteOut{Size: n}, nil, resp)
}

func (s *Server) doSyncfs(ctx filesystem.Context, h fuse.InHeader, resp []byte) (int, error) {
	if err := s.fs.Syncfs(ctx, h.Nodeid); err != nil {
		return replyError(err, h.Unique, resp)
	}
	return replyOk(h.Unique, nil, nil, resp)
}

/* marshalDirents serializes directory entries into the FUSE wire format.
 * Optimized to use unsafe pointers for zero-copy serialization. */
func marshalDirents(entries []filesystem.DirEntry, maxSize uint32) []byte {
	buf := make([]byte, maxSize)
	n := marshalDirentsBuf(entries, buf)
	return buf[:n]
}

/* marshalDirentsBuf writes directory entries directly into an existing buffer.
 * Returns the number of bytes written. */
func marshalDirentsBuf(entries []filesystem.DirEntry, buf []byte) int {
	maxSize := len(buf)
	direntSize := int(unsafe.Sizeof(fuse.Dirent{}))
	offset := 0
	for _, e := range entries {
		namelen := len(e.Name)
		entlen := direntSize + namelen
		padlen := (8 - (entlen & 7)) & 7
		total := entlen + padlen
		if offset+total > maxSize {
			break
		}
		// Write Dirent directly using unsafe pointer
		d := (*fuse.Dirent)(unsafe.Pointer(&buf[offset]))
		d.Ino = e.Ino
		d.Off = e.Offset
		d.Namelen = uint32(namelen)
		d.Type = e.Type
		offset += direntSize
		// Copy name
		copy(buf[offset:], e.Name)
		offset += namelen
		// Add padding (bytes are already zero)
		offset += padlen
	}
	return offset
}

/* marshalDirentsPlus serializes READDIRPLUS entries into the FUSE wire format.
 * Optimized to use unsafe pointers for zero-copy serialization. */
func marshalDirentsPlus(entries []filesystem.ReaddirplusEntry, maxSize uint32) []byte {
	buf := make([]byte, maxSize)
	n := marshalDirentsPlusBuf(entries, buf)
	return buf[:n]
}

/* marshalDirentsPlusBuf writes READDIRPLUS entries directly into an existing buffer.
 * Returns the number of bytes written. */
func marshalDirentsPlusBuf(entries []filesystem.ReaddirplusEntry, buf []byte) int {
	maxSize := len(buf)
	entOutSize := int(unsafe.Sizeof(fuse.EntryOut{}))
	direntSize := int(unsafe.Sizeof(fuse.Dirent{}))
	offset := 0
	for _, e := range entries {
		namelen := len(e.DirEntry.Name)
		entlen := entOutSize + direntSize + namelen
		padlen := (8 - (entlen & 7)) & 7
		total := entlen + padlen
		if offset+total > maxSize {
			break
		}
		// Write EntryOut directly using unsafe pointer
		eo := e.Entry.ToEntryOut()
		*(*fuse.EntryOut)(unsafe.Pointer(&buf[offset])) = eo
		offset += entOutSize
		// Write Dirent directly using unsafe pointer
		d := (*fuse.Dirent)(unsafe.Pointer(&buf[offset]))
		d.Ino = e.DirEntry.Ino
		d.Off = e.DirEntry.Offset
		d.Namelen = uint32(namelen)
		d.Type = e.DirEntry.Type
		offset += direntSize
		// Copy name
		copy(buf[offset:], e.DirEntry.Name)
		offset += namelen
		// Add padding (bytes are already zero)
		offset += padlen
	}
	return offset
}
