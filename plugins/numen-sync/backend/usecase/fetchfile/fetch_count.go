package fetchfile

import "sync/atomic"

// fetchCount is how far the download of an absent file has come. The download writes it while the readers of its
// progress read it.
type fetchCount struct {
	bytes    atomic.Int64
	total    atomic.Int64
	isStaged atomic.Bool
}

func newFetchCount() *fetchCount {
	return &fetchCount{bytes: atomic.Int64{}, total: atomic.Int64{}, isStaged: atomic.Bool{}}
}

func (c *fetchCount) SetBytes(n int64) { c.bytes.Store(n) }

func (c *fetchCount) SetTotal(n int64) { c.total.Store(n) }

func (c *fetchCount) MarkStaged() { c.isStaged.Store(true) }

// Read returns the bytes that came, at most the total, the total, and whether the stager brings the file down.
func (c *fetchCount) Read() (bytes, total int64, isStaged bool) {
	total = c.total.Load()
	return min(c.bytes.Load(), total), total, c.isStaged.Load()
}
