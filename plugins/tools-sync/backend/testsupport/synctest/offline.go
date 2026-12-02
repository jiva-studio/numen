package synctest

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/wiretest"
)

var errOffline = errors.New("this computer is offline")

// link is the connection of one computer to the network: its requests fail while it is off.
// A request for origin goes to dial: the public address of a server stays the address the computer dials, and the proxy of the test answers.
// While refusal is set, the link answers the writes of this computer as the server refuses them and counts them in refused. The refusal is per computer, not per
// server, so another computer of the same account still writes.
type link struct {
	isOffline    atomic.Bool
	origin, dial string
	server       *Server
	refusal      atomic.Pointer[writeRefusal]
	refused      atomic.Int32
}

// writeRefusal is how the server refuses a write: restricted by the operator with a reason code, or not allowed by the subscription.
type writeRefusal struct {
	isRestricted bool
	reasonCode   string
}

func (l *link) RoundTrip(r *http.Request) (*http.Response, error) {
	if l.isOffline.Load() {
		return nil, errOffline
	}
	if refusal := l.refusal.Load(); refusal != nil && isWrite(r.URL.Path) {
		return l.refuse(r, *refusal)
	}
	if l.server != nil && l.server.isBlobHost(r.URL.Host) {
		return l.server.roundTripBlob(r)
	}
	if l.dial != "" && r.URL.Host == l.origin {
		r = r.Clone(r.Context())
		r.URL.Host = l.dial
	}
	return http.DefaultTransport.RoundTrip(r)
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

func (l *link) refuse(r *http.Request, refusal writeRefusal) (*http.Response, error) {
	l.refused.Add(1)
	if r.Body != nil {
		if err := r.Body.Close(); err != nil {
			return nil, err
		}
	}
	recorder := httptest.NewRecorder()
	var err error
	if refusal.isRestricted {
		err = wiretest.WriteRestricted(recorder, r, refusal.reasonCode)
	} else {
		err = wiretest.WriteNotAllowed(recorder, r)
	}
	if err != nil {
		return nil, err
	}
	response := recorder.Result()
	response.Request = r
	return response, nil
}

func (c *Computer) GoOffline() { c.network.isOffline.Store(true) }

func (c *Computer) GoOnline() { c.network.isOffline.Store(false) }

// RestrictWrites makes the server refuse every write of this computer as it refuses the writes of an account the operator restricted to reading, with the
// reason code. Reads go on.
func (c *Computer) RestrictWrites(reasonCode string) {
	c.network.refusal.Store(&writeRefusal{isRestricted: true, reasonCode: reasonCode})
}

// RefuseWrites makes the server refuse every write of this computer as it refuses the writes the subscription does not allow. Reads go on.
func (c *Computer) RefuseWrites() {
	c.network.refusal.Store(&writeRefusal{isRestricted: false, reasonCode: ""})
}

// AllowWrites ends RestrictWrites and RefuseWrites.
func (c *Computer) AllowWrites() { c.network.refusal.Store(nil) }

// CountRefusedWrites returns how many writes of this computer the server refused since the first RestrictWrites or RefuseWrites.
func (c *Computer) CountRefusedWrites() int { return int(c.network.refused.Load()) }
