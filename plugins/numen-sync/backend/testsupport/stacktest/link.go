package stacktest

import (
	"errors"
	"net/http"
	"sync/atomic"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/writegate"
)

var errOffline = errors.New("this computer is offline")

// Link is the connection of one computer to the network: its requests fail while it is off.
// A request for a host of routes goes to the address it maps to: the public address of a server stays the address the computer dials, and the proxy of the test answers.
// writes refuses the writes of this computer only, so another computer of the same account still writes.
type Link struct {
	isOffline atomic.Bool
	routes    map[string]string
	server    *Server
	writes    *writegate.Gate
}

func (l *Link) RoundTrip(r *http.Request) (*http.Response, error) {
	if l.isOffline.Load() {
		return nil, errOffline
	}
	if response, isRefused, err := l.writes.Answer(r); isRefused {
		return response, err
	}
	if l.server != nil && l.server.isBlobHost(r.URL.Host) {
		return l.server.roundTripBlob(r)
	}
	if dial, isRouted := l.routes[r.URL.Host]; isRouted && dial != "" {
		r = r.Clone(r.Context())
		r.URL.Host = dial
	}
	return http.DefaultTransport.RoundTrip(r)
}

func (l *Link) SetOffline(isOffline bool) { l.isOffline.Store(isOffline) }

func (l *Link) GetWrites() *writegate.Gate { return l.writes }
