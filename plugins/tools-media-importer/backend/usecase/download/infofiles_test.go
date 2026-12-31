package download

import (
	"slices"
	"testing"
	"time"
)

func TestInfoFilesGetsAFileForAnHour(t *testing.T) {
	files := newInfoFiles()
	readAt := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	files.Put("https://video.example/tidal-mill", "/cache/tidal-mill.info.json", readAt)

	if path, ok := files.Get("https://video.example/tidal-mill", readAt.Add(59*time.Minute)); !ok || path != "/cache/tidal-mill.info.json" {
		t.Errorf("Get within the hour = %q, %v, want the saved file", path, ok)
	}
	if _, ok := files.Get("https://video.example/tidal-mill", readAt.Add(time.Hour)); ok {
		t.Error("Get after an hour found the file, want none")
	}
	if _, ok := files.Get("https://video.example/salt-marsh", readAt); ok {
		t.Error("Get of an address never put found a file")
	}
	if _, ok := files.Get("https://video.example/salt-marsh", time.Time{}); ok {
		t.Error("Get with a zero clock found an address never put")
	}
}

func TestInfoFilesReplacingAFileReturnsItAndTheExpiredFiles(t *testing.T) {
	files := newInfoFiles()
	start := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	files.Put("https://video.example/salt-marsh", "/cache/salt-marsh.info.json", start)
	files.Put("https://video.example/tidal-mill", "/cache/tidal-mill-1.info.json", start.Add(40*time.Minute))
	files.Put("https://video.example/old-harbor", "/cache/old-harbor.info.json", start.Add(50*time.Minute))

	stale := files.Put("https://video.example/tidal-mill", "/cache/tidal-mill-2.info.json", start.Add(time.Hour))

	slices.Sort(stale)
	want := []string{"/cache/salt-marsh.info.json", "/cache/tidal-mill-1.info.json"}
	if !slices.Equal(stale, want) {
		t.Errorf("Put returned %v, want %v", stale, want)
	}
	if path, ok := files.Get("https://video.example/tidal-mill", start.Add(80*time.Minute)); !ok || path != "/cache/tidal-mill-2.info.json" {
		t.Errorf("Get after the replacement = %q, %v, want the new file", path, ok)
	}
	if path, ok := files.Get("https://video.example/old-harbor", start.Add(80*time.Minute)); !ok || path != "/cache/old-harbor.info.json" {
		t.Errorf("Get of a usable file = %q, %v, want it kept", path, ok)
	}
	kept := files.TakeAll()
	slices.Sort(kept)
	if !slices.Equal(kept, []string{"/cache/old-harbor.info.json", "/cache/tidal-mill-2.info.json"}) {
		t.Errorf("the cache kept %v after expiring the old entries", kept)
	}
}

func TestInfoFilesTakeAllForgetsEveryFile(t *testing.T) {
	files := newInfoFiles()
	readAt := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	files.Put("https://video.example/tidal-mill", "/cache/tidal-mill.info.json", readAt)
	files.Put("https://video.example/salt-marsh", "/cache/salt-marsh.info.json", readAt)

	all := files.TakeAll()

	slices.Sort(all)
	want := []string{"/cache/salt-marsh.info.json", "/cache/tidal-mill.info.json"}
	if !slices.Equal(all, want) {
		t.Errorf("TakeAll returned %v, want %v", all, want)
	}
	if _, ok := files.Get("https://video.example/tidal-mill", readAt); ok {
		t.Error("Get after TakeAll found a file")
	}
	if rest := files.TakeAll(); len(rest) != 0 {
		t.Errorf("a second TakeAll returned %v, want none", rest)
	}
}
