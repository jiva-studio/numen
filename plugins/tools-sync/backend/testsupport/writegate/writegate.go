// Package writegate holds the refusals of writes that the link of a test computer answers in place of the sync server.
package writegate

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
)

// Gate refuses the writes of one computer while a refusal is set, as the server refuses them, and counts them. Reads go on.
// It also holds or refuses the uploads of blobs the computer sends to the bucket.
type Gate struct {
	refusal atomic.Pointer[refusal]
	refused atomic.Int32
	uploads uploads
}

type refusal struct {
	isRestricted bool
	reasonCode   string
}

// New returns a gate that lets every write through.
func New() *Gate {
	return &Gate{refusal: atomic.Pointer[refusal]{}, refused: atomic.Int32{}, uploads: uploads{mu: sync.Mutex{}, gathering: nil, refusedPart: "", mostAtOnce: 0}}
}

// Restrict refuses every write as the server refuses the writes of an account the operator restricted to reading, with the reason code.
func (g *Gate) Restrict(reasonCode string) {
	g.refusal.Store(&refusal{isRestricted: true, reasonCode: reasonCode})
}

// Refuse refuses every write as the server refuses the writes the subscription does not allow.
func (g *Gate) Refuse() { g.refusal.Store(&refusal{isRestricted: false, reasonCode: ""}) }

// Allow ends Restrict and Refuse.
func (g *Gate) Allow() { g.refusal.Store(nil) }

// CountRefused returns how many writes the gate refused.
func (g *Gate) CountRefused() int { return int(g.refused.Load()) }

// Answer returns the refusal of the server and true for a write while a refusal is set, and false for any other request.
func (g *Gate) Answer(r *http.Request) (*http.Response, bool, error) {
	if r.Method == http.MethodPut {
		return g.uploads.answer(r)
	}
	answer := g.refusal.Load()
	if answer == nil || !isWrite(r.URL.Path) {
		return nil, false, nil
	}
	g.refused.Add(1)
	if r.Body != nil {
		if err := r.Body.Close(); err != nil {
			return nil, true, err
		}
	}
	recorder := httptest.NewRecorder()
	var err error
	if answer.isRestricted {
		err = wiretest.WriteRestricted(recorder, r, answer.reasonCode)
	} else {
		err = wiretest.WriteNotAllowed(recorder, r)
	}
	if err != nil {
		return nil, true, err
	}
	response := recorder.Result()
	response.Request = r
	return response, true, nil
}

func isWrite(path string) bool {
	for _, procedure := range []string{
		syncv1connect.RevisionServiceCommitRevisionsProcedure,
		syncv1connect.BlobServiceReserveBlobsProcedure,
		syncv1connect.BlobServiceReserveMultipartBlobProcedure,
	} {
		if strings.HasSuffix(path, procedure) {
			return true
		}
	}
	return false
}
