package synctest

import (
	"errors"
	"net/http"
	"sync/atomic"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/writegate"
)

var errOffline = errors.New("this computer is offline")

// link is the connection of one computer to the network: its requests fail while it is off.
// A request for a host of routes goes to the address it maps to: the public address of a server stays the address the computer dials, and the proxy of the test answers.
// writes refuses the writes of this computer only, so another computer of the same account still writes.
type link struct {
	isOffline atomic.Bool
	routes    map[string]string
	server    *Server
	writes    *writegate.Gate
}

func (l *link) RoundTrip(r *http.Request) (*http.Response, error) {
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

func (c *Computer) GoOffline() { c.network.isOffline.Store(true) }

func (c *Computer) GoOnline() { c.network.isOffline.Store(false) }

// GetWrites returns the gate that refuses the writes of this computer as the server refuses them.
func (c *Computer) GetWrites() *writegate.Gate { return c.network.writes }
