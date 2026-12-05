package transfer

import (
	"errors"
	"sync/atomic"
)

var (
	// ErrNotAbsent means the vault does not list the file as absent.
	ErrNotAbsent = errors.New("the file is not listed as absent")
	// ErrNoRecord means the vault lists the file as absent and the sync has no record of it.
	ErrNoRecord = errors.New("the sync has no record of the file")
	// ErrHeadChanged means the head of the file on the server is not the one the vault lists.
	ErrHeadChanged = errors.New("the head of the file is not the one listed")
)

// FetchCount is how far the download of an absent file has come. The download writes it while the readers of its
// progress read it.
type FetchCount struct {
	bytes    atomic.Int64
	total    atomic.Int64
	isStaged atomic.Bool
}

// NewFetchCount returns the count of a download that has not begun.
func NewFetchCount() *FetchCount {
	return &FetchCount{bytes: atomic.Int64{}, total: atomic.Int64{}, isStaged: atomic.Bool{}}
}

// SetBytes records the bytes that came.
func (c *FetchCount) SetBytes(n int64) { c.bytes.Store(n) }

// SetTotal records the size of the file.
func (c *FetchCount) SetTotal(n int64) { c.total.Store(n) }

// MarkStaged records that the stager brings the file down, so its bytes are counted in the entries of the vault.
func (c *FetchCount) MarkStaged() { c.isStaged.Store(true) }

// Read returns the bytes that came, at most the total, the total, and whether the stager brings the file down.
func (c *FetchCount) Read() (bytes, total int64, isStaged bool) {
	total = c.total.Load()
	return min(c.bytes.Load(), total), total, c.isStaged.Load()
}
