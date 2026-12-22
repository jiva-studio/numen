package fakecompute

import (
	"net/http"
	"time"
)

// UsagePath is the endpoint of the used part of the monthly allowance, relative to URL.
const UsagePath = "/v1/usage"

// SetUsage sets the used percent and the reset time the fake answers; it is 0 and LimitEnd until then.
func (s *Server) SetUsage(percent int, resetAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.usedPercent, s.resetAt = percent, resetAt
}

// CountUsageReads returns how many requests for the usage the fake received, with or without the accepted bearer.
func (s *Server) CountUsageReads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.usageReads
}

func (s *Server) serveUsage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.usageReads++
	if r.Header.Get("Authorization") != "Bearer "+s.token {
		writeError(w, http.StatusUnauthorized, "no live session")
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	writeJSON(w, http.StatusOK, map[string]any{"used_percent": s.usedPercent, "reset_at": s.resetAt.UTC()})
}
