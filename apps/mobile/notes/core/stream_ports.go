package core

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/loopback"
)

// openStreamPortPath is the call that answers a port for the streams of the page. A web view opens at most six
// connections to one port, and a stream holds one for as long as it is open, so the page sends no stream to the port of
// its other calls. The server of the core serves each of these ports with the handler of the port of the page.
const openStreamPortPath = "/phone/OpenStreamPort"

func serveStreamPorts(ports *loopback.Ports, serve func(net.Listener), token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != openStreamPortPath || !hasBearerToken(r, token) {
			next.ServeHTTP(w, r)
			return
		}
		var request struct {
			Index int `json:"index"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, maxSmallRequestBytes)).Decode(&request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		port, opened, err := ports.Open(r.Context(), request.Index)
		if err != nil {
			http.Error(w, err.Error(), getStreamPortStatus(err))
			return
		}
		if opened != nil {
			serve(opened)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]int{"port": port}); err != nil {
			return
		}
	})
}

func getStreamPortStatus(err error) int {
	switch {
	case errors.Is(err, loopback.ErrIndex):
		return http.StatusBadRequest
	case errors.Is(err, loopback.ErrClosed):
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}
