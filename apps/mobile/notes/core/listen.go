package core

import (
	"errors"
	"net"
	"net/http"
)

func (r *runningCore) serve(listener net.Listener, report func(error)) {
	server := r.server
	// The caller already has the port, so a serve that ends on its own
	// leaves it with a port that has no listener. The error is written to
	// the stream the platform collects, and the port is reported as 0. Stop waits
	// for the serve to end, so nothing it reports comes after Stop.
	r.inFlight.Go(func() {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			return
		}
		r.isDown.Store(true)
		report(err)
	})
}

func (r *runningCore) isAccepting() bool {
	return !r.isDown.Load() && r.ports.IsAccepting()
}
