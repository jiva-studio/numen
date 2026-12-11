//go:build numen_debug

package engine

import "testing"

func TestMockTranscriberLifecycle(t *testing.T) {
	m := NewMockTranscriber()
	rec, err := m.Open(t.Context(), []byte("raw"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got := rec.GetDuration(); got != 2000 {
		t.Errorf("GetDuration() = %d, want 2000", got)
	}
	segs, err := rec.GetSegments(t.Context(), 0, 10)
	if err != nil || len(segs) != 1 || segs[0].From != 0 || segs[0].To != 1000 {
		t.Fatalf("first GetSegments = %+v, %v", segs, err)
	}
	segs2, err := rec.GetSegments(t.Context(), 0, 10)
	if err != nil || segs2 != nil {
		t.Fatalf("second GetSegments = %+v, %v; want nil, nil", segs2, err)
	}
	words, err := m.Transcribe(t.Context(), segs[0])
	if err != nil || words == "" {
		t.Errorf("Transcribe = %q, %v", words, err)
	}
	if err := rec.Close(); err != nil {
		t.Errorf("rec.Close = %v", err)
	}
	if err := m.Close(); err != nil {
		t.Errorf("m.Close = %v", err)
	}
}
