package parts

import (
	"errors"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// ErrFileChanged means the file changed while it was read; the pass tries it again later.
var ErrFileChanged = errors.New("the file changed while it was sent")

// PlainFile reads a file by ranges and ends with ErrFileChanged when its stat is not the one it began with.
type PlainFile struct {
	read func(start, length int64) (host.ByteRange, error)
	stat domain.FileStat
	size int64
}

// NewPlainFile returns the file that read reads by ranges, with the stat it began with.
func NewPlainFile(read func(start, length int64) (host.ByteRange, error), stat domain.FileStat) *PlainFile {
	return &PlainFile{read: read, stat: stat, size: stat.Size}
}

// ReadAt reads len(p) bytes of the file from off.
func (r *PlainFile) ReadAt(p []byte, off int64) (int, error) {
	count := 0
	for count < len(p) && off+int64(count) < r.size {
		length := min(int64(len(p)-count), host.MaxReadBytes)
		got, err := r.read(off+int64(count), length)
		if err != nil {
			return count, err
		}
		if r.isChanged(got.Stat) {
			return count, ErrFileChanged
		}
		if len(got.Content) == 0 {
			return count, io.ErrUnexpectedEOF
		}
		count += copy(p[count:], got.Content)
	}
	if count < len(p) {
		return count, io.EOF
	}
	return count, nil
}

func (r *PlainFile) isChanged(now domain.FileStat) bool {
	return now.Hash != r.stat.Hash || now.Size != r.stat.Size || !now.ModTime.Equal(r.stat.ModTime)
}

// Check returns ErrFileChanged when the stat of the file is not the one it began with.
func (r *PlainFile) Check() error {
	got, err := r.read(0, 1)
	if err != nil {
		return err
	}
	if r.isChanged(got.Stat) {
		return ErrFileChanged
	}
	return nil
}
