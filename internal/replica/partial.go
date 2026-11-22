package replica

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/aaronflorey/unison-rs/internal/core"
	"golang.org/x/sys/unix"
)

func (l *Local) ReadFileAt(abs string, offset int64) (io.ReadCloser, error) {
	if offset < 0 {
		return nil, errors.New("negative read offset")
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func (l *Local) FingerprintPrefix(abs string, length int64) (core.Fingerprint, error) {
	if length < 0 {
		return core.ZeroFp, errors.New("negative prefix length")
	}
	f, err := l.ReadFile(abs)
	if err != nil {
		return core.ZeroFp, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.CopyN(h, f, length); err != nil {
		return core.ZeroFp, err
	}
	var fp core.Fingerprint
	copy(fp[:], h.Sum(nil))
	return fp, nil
}

// OpenPartial refuses links and requires the approved prefix length at open.
func (l *Local) OpenPartial(dstAbs string, offset int64) (*os.File, string, error) {
	path := PartialName(l.Canon(), dstAbs)
	if offset < 0 {
		return nil, path, errors.New("negative partial offset")
	}
	flags := unix.O_WRONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	if offset == 0 {
		flags |= unix.O_CREAT | unix.O_EXCL
	}
	fd, err := unix.Open(path, flags, 0o666)
	if err != nil {
		return nil, path, &os.PathError{Op: "open partial", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(fd), path)
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, path, err
	}
	if !st.Mode().IsRegular() || st.Size() != offset {
		f.Close()
		return nil, path, fmt.Errorf("partial file changed before append: %s", path)
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		f.Close()
		return nil, path, err
	}
	return f, path, nil
}

func (l *Local) WritePartial(dstAbs string, offset int64, data io.Reader) (string, error) {
	f, path, err := l.OpenPartial(dstAbs, offset)
	if err != nil {
		return path, err
	}
	_, err = io.Copy(f, data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	return path, err
}
