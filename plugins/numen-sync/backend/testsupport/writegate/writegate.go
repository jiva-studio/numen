// Package writegate holds the refusals of uploads that the link of a test computer answers in place of the bucket.
package writegate

import (
	"net/http"
	"strconv"
	"sync/atomic"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/bucketedge"
)

// Gate can refuse the uploads of one part number that one computer sends to the bucket.
type Gate struct {
	refusedPart atomic.Int64
}

// New returns a gate that lets every upload through.
func New() *Gate { return &Gate{refusedPart: atomic.Int64{}} }

// RefuseUploadOfPart makes the bucket answer 503 to every upload of the part with the number; 0 lifts it.
func (g *Gate) RefuseUploadOfPart(part int) { g.refusedPart.Store(int64(part)) }

// Answer returns the refusal of the bucket and true for an upload of the refused part, and false for any other request.
func (g *Gate) Answer(r *http.Request) (*http.Response, bool, error) {
	part := g.refusedPart.Load()
	if r.Method != http.MethodPut || part == 0 || r.URL.Query().Get("partNumber") != strconv.FormatInt(part, 10) {
		return nil, false, nil
	}
	if r.Body != nil {
		if err := r.Body.Close(); err != nil {
			return nil, true, err
		}
	}
	return bucketedge.AnswerError(r, http.StatusServiceUnavailable), true, nil
}
