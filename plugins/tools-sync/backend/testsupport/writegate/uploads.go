package writegate

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/bucketedge"
)

// uploads holds the uploads of blobs of one computer: it can refuse the uploads of one part number, and gather the next
// uploads so that the uploads the computer runs at once reach the bucket at once.
type uploads struct {
	mu          sync.Mutex
	gathering   *gathering
	refusedPart string
	mostAtOnce  int
}

type gathering struct {
	want    int
	arrived int
	open    chan struct{}
}

// RefuseUploadOfPart makes the bucket answer 503 to every upload of the part with the number; 0 lifts it.
func (g *Gate) RefuseUploadOfPart(part int) {
	g.uploads.mu.Lock()
	defer g.uploads.mu.Unlock()
	g.uploads.refusedPart = ""
	if part != 0 {
		g.uploads.refusedPart = strconv.Itoa(part)
	}
}

// GatherUploads holds the next uploads until n of them wait together, or a second has passed, and then lets them all go.
func (g *Gate) GatherUploads(n int) {
	g.uploads.mu.Lock()
	defer g.uploads.mu.Unlock()
	g.uploads.gathering = &gathering{want: n, arrived: 0, open: make(chan struct{})}
}

// GetMostUploadsAtOnce returns the most uploads that waited together at a gathering.
func (g *Gate) GetMostUploadsAtOnce() int {
	g.uploads.mu.Lock()
	defer g.uploads.mu.Unlock()
	return g.uploads.mostAtOnce
}

func (u *uploads) answer(r *http.Request) (*http.Response, bool, error) {
	u.mu.Lock()
	isRefused := u.refusedPart != "" && r.URL.Query().Get("partNumber") == u.refusedPart
	current := u.gathering
	if !isRefused && current != nil {
		current.arrived++
		u.mostAtOnce = max(u.mostAtOnce, current.arrived)
		if current.arrived >= current.want {
			u.open(current)
		}
	}
	u.mu.Unlock()
	if isRefused && r.Body != nil {
		if err := r.Body.Close(); err != nil {
			return nil, true, err
		}
	}
	if isRefused {
		return bucketedge.AnswerError(r, http.StatusServiceUnavailable), true, nil
	}
	if current != nil {
		u.wait(current)
	}
	return nil, false, nil
}

func (u *uploads) wait(current *gathering) {
	select {
	case <-current.open:
	case <-time.After(time.Second):
		u.mu.Lock()
		u.open(current)
		u.mu.Unlock()
	}
}

func (u *uploads) open(current *gathering) {
	if u.gathering == current {
		close(current.open)
		u.gathering = nil
	}
}
