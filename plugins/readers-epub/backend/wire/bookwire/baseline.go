package bookwire

import (
	"strconv"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/api"
)

// ParseBaseline reads the size and modification time of the bytes a book was read from out of the
// text of two numbers. It returns nil when size is no number, and a zero time when mtime is none.
func ParseBaseline(size, mtime string) *api.FileStat {
	// gomutants:disable-next-line INTEGER_DECREMENT reason="a 63-bit integer holds every file size, as it holds every nanosecond time before 2116"
	bytes, err := strconv.ParseInt(size, 10, 64)
	if err != nil {
		return nil
	}
	// gomutants:disable-next-line INTEGER_DECREMENT reason="a 63-bit integer holds every nanosecond time before 2116"
	stamp, err := strconv.ParseInt(mtime, 10, 64)
	if err != nil {
		stamp = 0
	}
	return &api.FileStat{Path: "", Size: bytes, Mtime: stamp}
}
