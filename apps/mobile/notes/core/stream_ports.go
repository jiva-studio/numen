package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"slices"
	"sync"
)

// openStreamPortPath is the call that answers a port for the streams of the page. A web view opens at most six
// connections to one port, and a stream holds one for as long as it is open, so the page sends no stream to the port of
// its other calls.
const openStreamPortPath = "/phone/OpenStreamPort"

var errStreamPortIndex = errors.New("a port for streams is opened after the ports before it")

// streamPorts holds the loopback ports opened for the streams of the page, in their order. The server of the core
// serves each one, with the handler of its own port.
type streamPorts struct {
	mu       sync.Mutex
	serve    func(net.Listener)
	ports    []int
	isClosed bool
}

// open returns the port at index and opens it when it is the next one. A page that loads again asks from 0 and gets the
// ports that are open.
func (s *streamPorts) open(ctx context.Context, index int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.isClosed {
		return 0, http.ErrServerClosed
	}
	if index < 0 || index > len(s.ports) {
		return 0, errStreamPortIndex
	}
	if index < len(s.ports) {
		return s.ports[index], nil
	}
	listener, err := listenLocal(ctx)
	if err != nil {
		return 0, err
	}
	s.ports = append(s.ports, listener.port)
	s.serve(listener)
	return listener.port, nil
}

// close keeps new ports from opening. The shutdown of the server closes the open ones.
func (s *streamPorts) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isClosed = true
}

func (s *streamPorts) isAccepting() bool {
	s.mu.Lock()
	ports := slices.Clone(s.ports)
	s.mu.Unlock()
	return !slices.ContainsFunc(ports, func(port int) bool { return !isAccepting(port) })
}

func serveStreamPorts(ports *streamPorts, token string, next http.Handler) http.Handler {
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
		port, err := ports.open(r.Context(), request.Index)
		if err != nil {
			http.Error(w, err.Error(), getStreamPortStatus(err))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]int{"port": port}); err != nil {
			return
		}
	})
}

func getStreamPortStatus(err error) int {
	switch {
	case errors.Is(err, errStreamPortIndex):
		return http.StatusBadRequest
	case errors.Is(err, http.ErrServerClosed):
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}
