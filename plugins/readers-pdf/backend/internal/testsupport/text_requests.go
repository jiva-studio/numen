package testsupport

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/extract"
)

// TextRequests records the files whose missing text is asked for. The error of "WriteMissingText" is by path.
type TextRequests struct {
	*callErrors
	mu       sync.Mutex
	requests []extract.Request
}

func NewTextRequests() *TextRequests {
	return &TextRequests{callErrors: newCallErrors(), mu: sync.Mutex{}, requests: nil}
}

// TakeRequests returns the requests since the last call.
func (r *TextRequests) TakeRequests() []extract.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	requests := r.requests
	r.requests = nil
	return requests
}

func (r *TextRequests) WriteMissingText(ctx context.Context, req extract.Request) error {
	r.mu.Lock()
	r.requests = append(r.requests, req)
	r.mu.Unlock()
	return r.check(ctx, "WriteMissingText", req.Path)
}
