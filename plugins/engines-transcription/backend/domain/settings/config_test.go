package settings

import "testing"

func TestDefaults(t *testing.T) {
	cfg := NewDefaultConfig()
	if cfg.Runtime != "" || cfg.Dir != "" || cfg.Threads != 0 || cfg.Workers != 0 || cfg.ReportProgress != nil || !cfg.ShouldDownload {
		t.Errorf("Defaults() = %+v", cfg)
	}
	if cfg.Model != GetModels()[0] {
		t.Errorf("Defaults().Model = %+v, want %+v", cfg.Model, GetModels()[0])
	}
	wantSegmenter := SegmenterModel{Name: "silero-vad", Dependency: "silero-vad"}
	if cfg.Segmenter != wantSegmenter {
		t.Errorf("Defaults().Segmenter = %+v, want %+v", cfg.Segmenter, wantSegmenter)
	}
}

func TestUnsetThreadsTakeTheCoresGiven(t *testing.T) {
	if got := NewDefaultConfig().GetThreads(7); got != 7 {
		t.Errorf("unset threads gave %d, want 7", got)
	}
	cfg := NewDefaultConfig()
	cfg.Threads = 1
	if got := cfg.GetThreads(7); got != 1 {
		t.Errorf("1 thread gave %d", got)
	}
	cfg.Threads = 3
	if got := cfg.GetThreads(7); got != 3 {
		t.Errorf("3 threads gave %d", got)
	}
}

func TestFindModel(t *testing.T) {
	models := GetModels()
	for _, want := range models {
		got, ok := FindModel(want.Name)
		if !ok || got != want {
			t.Errorf("FindModel(%q) = %+v, %v; want %+v, true", want.Name, got, ok, want)
		}
	}
	got, ok := FindModel("nonexistent-model")
	if ok || got != (ParakeetModel{}) {
		t.Errorf("FindModel(nonexistent) = %+v, %v; want zero, false", got, ok)
	}
}

func TestSegmenterModelDefaultsAndOverrides(t *testing.T) {
	var zero SegmenterModel
	if got := zero.GetThreshold(); got != 0.5 {
		t.Errorf("GetThreshold() = %v, want 0.5", got)
	}
	if got := zero.GetSilenceLength(); got != 500 {
		t.Errorf("GetSilenceLength() = %d, want 500", got)
	}
	if got := zero.GetPadding(); got != 200 {
		t.Errorf("GetPadding() = %d, want 200", got)
	}
	if got := zero.GetLongestSegment(); got != 30000 {
		t.Errorf("GetLongestSegment() = %d, want 30000", got)
	}
	if got := zero.GetShortestSegment(); got != 100 {
		t.Errorf("GetShortestSegment() = %d, want 100", got)
	}
	if got := zero.GetShortestPause(); got != 2500 {
		t.Errorf("GetShortestPause() = %d, want 2500", got)
	}

	custom := SegmenterModel{
		Threshold: 0.75,
		Silence:   800,
		Pad:       350,
		Longest:   15000,
		Shortest:  250,
		Least:     4000,
	}
	if got := custom.GetThreshold(); got != 0.75 {
		t.Errorf("GetThreshold() = %v, want 0.75", got)
	}
	if got := custom.GetSilenceLength(); got != 800 {
		t.Errorf("GetSilenceLength() = %d, want 800", got)
	}
	if got := custom.GetPadding(); got != 350 {
		t.Errorf("GetPadding() = %d, want 350", got)
	}
	if got := custom.GetLongestSegment(); got != 15000 {
		t.Errorf("GetLongestSegment() = %d, want 15000", got)
	}
	if got := custom.GetShortestSegment(); got != 250 {
		t.Errorf("GetShortestSegment() = %d, want 250", got)
	}
	if got := custom.GetShortestPause(); got != 4000 {
		t.Errorf("GetShortestPause() = %d, want 4000", got)
	}
}
