package pull_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/layer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

const (
	guidePath = "Books/Guide.pdf"
	heavySize = 5 << 20
)

func newPhonePair(t *testing.T) *pair {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	a := synctest.NewFirstComputer(t, server, clock, source, words)
	a.Connect(t, source)
	b := synctest.NewPhone(t, server, clock, target, words, a)
	a.RotateVaultKeys(t)
	b.ConnectExisting(t, target, a.Link(t, source).RemoteVaultID)
	return &pair{server: server, a: a, b: b, vault: a.GetVault(t, source)}
}

func getHeavy() string { return strings.Repeat("g", heavySize) }

func countBlobURLCalls(p *pair) int {
	return p.server.CountCalls(syncv1connect.BlobServiceGetBlobUrlsProcedure)
}

func TestPullChanges_DownloadsANoteOfAnySizeAtOnceOnAPhone(t *testing.T) {
	p := newPhonePair(t)
	long := strings.Repeat("milk and bread. ", 1<<18)
	p.push(t, "Journal.md", long, nil)

	p.pull(t, trustAll)

	if text, ok := p.b.ReadNote(target, "Journal.md"); !ok || text != long {
		t.Errorf("note of %d bytes (there: %v), want the whole text", len(text), ok)
	}
	if p.b.IsAbsent(t, target, "Journal.md") {
		t.Error("a note is listed as absent")
	}
}

func TestPullChanges_DownloadsAnImageUpToTheLimitAtOnceOnAPhone(t *testing.T) {
	p := newPhonePair(t)
	small := strings.Repeat("p", layer.AtOnceImageLimit)
	p.push(t, "Pictures/Lake.png", small, nil)

	p.pull(t, trustAll)

	if text, ok := p.b.ReadNote(target, "Pictures/Lake.png"); !ok || text != small {
		t.Errorf("image of %d bytes (there: %v), want the whole file", len(text), ok)
	}
}

func TestPullChanges_ListsAnImageOverTheLimitAsAbsentOnAPhone(t *testing.T) {
	p := newPhonePair(t)
	p.push(t, "Pictures/Big.png", strings.Repeat("p", layer.AtOnceImageLimit+1), nil)

	p.pull(t, trustAll)

	if !p.b.IsAbsent(t, target, "Pictures/Big.png") {
		t.Errorf("absent files = %+v, want the large image", p.b.ListAbsent(t, target))
	}
}

func TestPullChanges_DownloadsAHeavyFileAtOnceWhenOnDemandIsOff(t *testing.T) {
	p := newPair(t)
	p.push(t, guidePath, getHeavy(), nil)

	p.pull(t, trustAll)

	if text, ok := p.b.ReadNote(target, guidePath); !ok || text != getHeavy() {
		t.Errorf("file of %d bytes (there: %v), want the whole file", len(text), ok)
	}
	if len(p.b.ListAbsent(t, target)) != 0 {
		t.Error("a device with on demand off listed a file as absent")
	}
}

func TestPullChanges_ListsTheNewHeadOfAnAbsentFileAndDownloadsNothing(t *testing.T) {
	p := newPhonePair(t)
	first := p.push(t, guidePath, getHeavy(), nil)
	p.pull(t, trustAll)
	newer := strings.Repeat("h", heavySize)
	p.push(t, guidePath, newer, &first)
	before := countBlobURLCalls(p)

	result := p.pull(t, trustAll)

	listed := p.b.ListAbsent(t, target)
	if len(listed) != 1 || listed[0].Hash != note.Hash([]byte(newer)) {
		t.Errorf("absent files = %+v, want the entry of the new head", listed)
	}
	if after := countBlobURLCalls(p); after != before {
		t.Errorf("blob URL requests grew from %d to %d, want no download of a change nobody opened", before, after)
	}
	if len(result.Conflicts) != 0 {
		t.Errorf("conflicts = %v, want none: an absent file equals its base", result.Conflicts)
	}
}

func TestPullChanges_KeepsTheFilesOnDiskWhenOnDemandTurnsOnAndListsOnlyNewHeavyFiles(t *testing.T) {
	p := newPair(t)
	p.push(t, guidePath, getHeavy(), nil)
	p.pull(t, trustAll)
	p.b.LazyHeavy = true
	p.push(t, "Books/Atlas.pdf", getHeavy(), nil)

	p.pull(t, trustAll)

	if text, ok := p.b.ReadNote(target, guidePath); !ok || text != getHeavy() {
		t.Errorf("file already on disk = %d bytes (there: %v), want it kept", len(text), ok)
	}
	if listed := p.b.ListAbsent(t, target); len(listed) != 1 || listed[0].Path != "Books/Atlas.pdf" {
		t.Errorf("absent files = %+v, want only the new heavy file", listed)
	}
}

func TestPullChanges_ListsNothingNewAfterOnDemandTurnsOffAndTheAbsentFileStaysFetchable(t *testing.T) {
	p := newPhonePair(t)
	p.push(t, guidePath, getHeavy(), nil)
	p.pull(t, trustAll)
	p.b.LazyHeavy = false
	p.push(t, "Books/Atlas.pdf", getHeavy(), nil)

	p.pull(t, trustAll)

	if text, ok := p.b.ReadNote(target, "Books/Atlas.pdf"); !ok || text != getHeavy() {
		t.Errorf("new file = %d bytes (there: %v), want it downloaded at once", len(text), ok)
	}
	if err := p.b.FetchDeps().NewFetchFile().Execute(t.Context(), target, guidePath); err != nil {
		t.Fatalf("fetch of the absent file = %v, want nil", err)
	}
	if text, ok := p.b.ReadNote(target, guidePath); !ok || text != getHeavy() || p.b.IsAbsent(t, target, guidePath) {
		t.Errorf("fetched file = %d bytes (there: %v), want the whole file placed", len(text), ok)
	}
}
