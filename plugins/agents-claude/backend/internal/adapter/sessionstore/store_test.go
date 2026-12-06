package sessionstore

import (
	"strconv"
	"testing"
)

func TestSessionsLRUAndEviction(t *testing.T) {
	if maxSessions != 64 {
		t.Fatalf("maxSessions = %d, want 64", maxSessions)
	}
	s := New()
	if got := s.Get(""); got != "" {
		t.Errorf("get empty = %q", got)
	}
	s.Set("", "s0")
	s.Set("k0", "")
	if got := s.Get("k0"); got != "" || len(s.order) != 0 {
		t.Errorf("empty key/session should not store: got=%q order=%d", got, len(s.order))
	}

	for i := range maxSessions {
		s.Set("k"+strconv.Itoa(i), "s"+strconv.Itoa(i))
	}
	if s.Get("k0") != "s0" {
		t.Fatalf("k0 evicted early")
	}
	// Touch k0 so k1 becomes the oldest.
	s.Set("k0", "s0-updated")
	s.Set("k64", "s64")

	if s.Get("k0") != "s0-updated" {
		t.Errorf("k0 = %q, want s0-updated", s.Get("k0"))
	}
	if s.Get("k1") != "" {
		t.Errorf("k1 should be evicted, got %q", s.Get("k1"))
	}
	if s.Get("k64") != "s64" {
		t.Errorf("k64 = %q, want s64", s.Get("k64"))
	}
}
