package history_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/history"
)

func TestSharedHistoryAcceptsMissingHashesAndCleanPaths(t *testing.T) {
	hash := strings.Repeat("ab", 32)
	for _, entry := range []history.Entry{
		{Kind: history.KindCreate, Path: "Heat.md", HashAfter: hash},
		{Kind: history.KindRemove, Path: "Trash/Heat.md", PathBefore: "Heat.md", HashBefore: hash},
		{Kind: history.KindMove, Path: "Physics/Heat.md", PathBefore: "Heat.md"},
		{Kind: history.KindWrite, Path: "Heat.md", HashBefore: hash, HashAfter: hash},
	} {
		if !(history.SharedEntry{Entry: entry}).IsValid() {
			t.Errorf("valid entry rejected: %+v", entry)
		}
	}
}

func TestSharedHistoryRejectsInvalidPathsAndHashesInEitherPosition(t *testing.T) {
	for _, path := range []string{"", ".", "../Heat.md", "/Heat.md", "a/../Heat.md", "a\\b", "a\x00b", ".NUMEN/file"} {
		entry := history.Entry{Kind: history.KindMove, Path: path, PathBefore: "Heat.md"}
		if (history.SharedEntry{Entry: entry}).IsValid() {
			t.Errorf("accepted destination %q", path)
		}
		if path != "" {
			entry.Path, entry.PathBefore = entry.PathBefore, entry.Path
			if (history.SharedEntry{Entry: entry}).IsValid() {
				t.Errorf("accepted origin %q", path)
			}
		}
	}
	for _, hash := range []string{"a", strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("g", 64)} {
		entry := history.Entry{Kind: history.KindWrite, Path: "Heat.md", HashBefore: hash}
		if (history.SharedEntry{Entry: entry}).IsValid() {
			t.Errorf("accepted previous hash %q", hash)
		}
		entry.HashBefore, entry.HashAfter = "", hash
		if (history.SharedEntry{Entry: entry}).IsValid() {
			t.Errorf("accepted new hash %q", hash)
		}
	}
}

func TestHistoryExpiresOldestFilesUntilTheRestFit(t *testing.T) {
	cutoff := getNoon()
	files := []history.FileState{
		{Name: "c", Size: 7, LastTime: cutoff, ModTime: cutoff.Add(-time.Hour)},
		{Name: "b", Size: 5, ModTime: cutoff},
		{Name: "a", Size: 3, LastTime: cutoff.Add(-time.Minute), ModTime: cutoff.Add(time.Hour)},
	}
	original := slices.Clone(files)
	for _, c := range []struct {
		size int64
		want []history.FileState
	}{
		{15, []history.FileState{files[2]}},
		{12, []history.FileState{files[2]}},
		{11, []history.FileState{files[2], files[1]}},
		{0, []history.FileState{files[2], files[1], files[0]}},
	} {
		if got := history.SelectExpired(files, cutoff, c.size); !slices.Equal(got, c.want) {
			t.Errorf("expired at %d bytes: %v, want %v", c.size, got, c.want)
		}
	}
	if !slices.Equal(files, original) {
		t.Error("selecting expired files changed the input order")
	}
}
