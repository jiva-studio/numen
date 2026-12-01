package host_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

func TestSearchLimitAndFloorSourceConstants(t *testing.T) {
	if host.MaxEmbeddedTexts != 256 {
		t.Errorf("MaxEmbeddedTexts = %d, want 256", host.MaxEmbeddedTexts)
	}
	if host.MaxEmbeddedBytes != 8192 {
		t.Errorf("MaxEmbeddedBytes = %d, want 8192", host.MaxEmbeddedBytes)
	}
	if host.MaxSampledQueries != 256 {
		t.Errorf("MaxSampledQueries = %d, want 256", host.MaxSampledQueries)
	}
	if host.MaxSampledChunks != 500 {
		t.Errorf("MaxSampledChunks = %d, want 500", host.MaxSampledChunks)
	}
	if host.FloorFromDefault != 1 || host.FloorFromModelHint != 2 || host.FloorFromStore != 3 {
		t.Errorf("floor sources = (%d, %d, %d), want (1, 2, 3)", host.FloorFromDefault, host.FloorFromModelHint, host.FloorFromStore)
	}
	if host.DefaultSearchedResultsPerSource != 3 {
		t.Errorf("DefaultSearchedResultsPerSource = %d, want 3", host.DefaultSearchedResultsPerSource)
	}
	if host.MaxExcerptBytes != 1200 {
		t.Errorf("MaxExcerptBytes = %d, want 1200", host.MaxExcerptBytes)
	}
	if host.DefaultSearchedResults != 20 {
		t.Errorf("DefaultSearchedResults = %d, want 20", host.DefaultSearchedResults)
	}
	if host.MaxSearchedResults != 500 {
		t.Errorf("MaxSearchedResults = %d, want 500", host.MaxSearchedResults)
	}
}

func TestReadIndexChangedEvent(t *testing.T) {
	if id, ok := host.ReadIndexChangedEvent("unrelated"); ok || id != "" {
		t.Errorf("unrelated event = (%q, %v), want (\"\", false)", id, ok)
	}
}
