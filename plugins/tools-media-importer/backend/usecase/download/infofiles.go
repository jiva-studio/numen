package download

import (
	"sync"
	"time"
)

// infoLifetime stays well under the six hours after which YouTube stops serving the signed format URLs
// that the saved info holds.
const infoLifetime = time.Hour

type savedInfo struct {
	path   string
	readAt time.Time
}

// infoFiles is the files that hold the info yt-dlp printed for an address, each usable for an hour after
// it was read.
type infoFiles struct {
	mu    sync.Mutex
	saved map[string]savedInfo
}

// newInfoFiles returns an empty set of info files.
func newInfoFiles() *infoFiles {
	return &infoFiles{mu: sync.Mutex{}, saved: map[string]savedInfo{}}
}

// Get returns the file of the info of the address, while it is usable at now.
func (f *infoFiles) Get(address string, now time.Time) (string, bool) {
	f.mu.Lock()
	saved, ok := f.saved[address]
	f.mu.Unlock()
	if !ok || now.Sub(saved.readAt) >= infoLifetime {
		return "", false
	}
	return saved.path, true
}

// Put keeps the file of the info of the address, read at now, and returns the files to delete: the one it
// replaces and every file no longer usable at now.
func (f *infoFiles) Put(address, path string, now time.Time) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var stale []string
	for one, saved := range f.saved {
		if one == address || now.Sub(saved.readAt) >= infoLifetime {
			stale = append(stale, saved.path)
			delete(f.saved, one)
		}
	}
	f.saved[address] = savedInfo{path: path, readAt: now}
	return stale
}

// TakeAll forgets every file and returns them, to delete.
func (f *infoFiles) TakeAll() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	all := make([]string, 0, len(f.saved))
	for _, one := range f.saved {
		all = append(all, one.path)
	}
	clear(f.saved)
	return all
}
