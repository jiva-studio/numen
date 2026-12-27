package vaultnames_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/vaultnames"
)

const (
	renamedComposed   string = "\u0419огурт.md"
	renamedDecomposed string = "\u0418\u0306огурт.md"
	missingComposed   string = "\u0419од.md"
)

func TestFiles_FindsAFileRenamedWhileTheNamesAreRead(t *testing.T) {
	disk := newDiskStub(map[string]string{renamedDecomposed: "milk"})
	firstFiles := createPage(createChange(host.EventFileAdded, 1, 1, decomposed))
	firstFiles.HasMore = true
	files := vaultnames.New().GetFiles(vaultID, createPagedFeed(
		t, disk, createPage(), firstFiles, createPage(createChange(host.EventFileAdded, 2, 2, plain)),
		createPage(createChange(host.EventFileMoved, 1, 3, renamedDecomposed)),
	))

	content, stat, err := files.Read(t.Context(), renamedComposed)

	if err != nil || string(content) != "milk" || stat.Path != renamedComposed {
		t.Errorf("read = %q at %q, %v, want milk at %q", content, stat.Path, err, renamedComposed)
	}
}

func TestFiles_ForgetsTheNameOfAFileRemovedWhileTheNamesAreRead(t *testing.T) {
	disk := newDiskStub(map[string]string{composed: "tea"})
	files := vaultnames.New().GetFiles(vaultID, createPagedFeed(
		t, disk, createPage(), createPage(createChange(host.EventFileAdded, 1, 1, decomposed)),
		createPage(createChange(host.EventFileRemoved, 1, 2, decomposed), createChange(host.EventFileAdded, 2, 3, composed)),
	))
	if _, err := files.StatFile(t.Context(), missingComposed); !errors.Is(err, host.ErrNotExist) {
		t.Fatalf("stat of a missing file = %v, want %v", err, host.ErrNotExist)
	}

	content, _, err := files.Read(t.Context(), composed)

	if err != nil || string(content) != "tea" {
		t.Errorf("read = %q, %v, want tea", content, err)
	}
}

func TestFiles_ReadsTheNamesAgainWhenARemovalIsDroppedFromTheFeedWhileTheyAreRead(t *testing.T) {
	disk := newDiskStub(map[string]string{composed: "tea"})
	reset := host.FileChangePage{IsReset: true}
	files := vaultnames.New().GetFiles(vaultID, createPagedFeed(
		t, disk, createPage(), createPage(createChange(host.EventFileAdded, 1, 1, decomposed)), reset,
		reset, createPage(), createPage(createChange(host.EventFileAdded, 2, 3, composed)), createPage(),
	))
	if _, err := files.StatFile(t.Context(), missingComposed); !errors.Is(err, host.ErrNotExist) {
		t.Fatalf("stat of a missing file = %v, want %v", err, host.ErrNotExist)
	}

	content, _, err := files.Read(t.Context(), composed)

	if err != nil || string(content) != "tea" {
		t.Errorf("read = %q, %v, want tea", content, err)
	}
}
