package share_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func TestKeys_HoldOneKeyForEachEpochAndReplaceTheKeyOfAnEpoch(t *testing.T) {
	keys := share.Keys{}.Add(0, newKey(1)).Add(1, newKey(2)).Add(0, newKey(3))

	if got, ok := keys.Get(0); !ok || got != newKey(3) {
		t.Errorf("key of epoch 0 = %x (%v), want the replacing key", got, ok)
	}
	if got, ok := keys.Get(1); !ok || got != newKey(2) {
		t.Errorf("key of epoch 1 = %x (%v), want the second key", got, ok)
	}
	if _, ok := keys.Get(2); ok {
		t.Error("a key of an epoch nobody added")
	}
	if len(keys) != 2 {
		t.Errorf("%d keys, want 2", len(keys))
	}
}

func TestOwnerBody_ReadsBackWhatItWroteAndKeepsRemovedReaders(t *testing.T) {
	removed := time.Date(2026, time.November, 24, 9, 0, 0, 0, time.UTC)
	body := share.OwnerBody{
		Folder: "Life/Food", Keys: share.Keys{}.Add(0, newKey(1)),
		Readers: []share.Reader{
			{Root: bytes.Repeat([]byte{1}, 32), Chain: []byte{9}, Label: "Anna", Fingerprint: "0F3A", AddedAt: removed.Add(-time.Hour)},
			{Root: bytes.Repeat([]byte{2}, 32), Chain: []byte{8}, Label: "Bo", Fingerprint: "A1B2", AddedAt: removed.Add(-time.Hour), RemovedAt: removed},
		},
	}

	raw, err := body.Encode()
	if err != nil {
		t.Fatal(err)
	}
	read, err := share.ParseOwnerBody(raw)

	if err != nil {
		t.Fatal(err)
	}
	if read.Folder != "Life/Food" || len(read.Readers) != 2 || !read.Readers[0].IsActive() || read.Readers[1].IsActive() ||
		!read.Readers[1].RemovedAt.Equal(removed) || read.Readers[1].GetState() != share.StateRemoved {
		t.Errorf("body = %+v, want the folder and both readers, the second removed", read)
	}
	if key, ok := read.Keys.Get(0); !ok || key != newKey(1) {
		t.Errorf("key of epoch 0 = %x (%v), want the key that was sealed", key, ok)
	}
}

func TestCheckReader_RefusesAnActiveReaderAndALabelOfAnotherPersonUnlessConfirmed(t *testing.T) {
	anna, bo := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	readers := []share.Reader{
		{Root: anna, Label: "Anna"},
		{Root: bo, Label: "Bo", RemovedAt: time.Date(2026, time.November, 24, 9, 0, 0, 0, time.UTC)},
	}
	for name, c := range map[string]struct {
		root        []byte
		label       string
		isConfirmed bool
		want        error
	}{
		"an active reader":                  {root: anna, label: "Anna", want: share.ErrAlreadyReader},
		"an active reader with a new label": {root: anna, label: "Annie", want: share.ErrAlreadyReader},
		"a label of another person":         {root: bytes.Repeat([]byte{3}, 32), label: "anna", want: share.ErrChangedIdentity},
		"the label confirmed":               {root: bytes.Repeat([]byte{3}, 32), label: "Anna", isConfirmed: true},
		"a removed reader again":            {root: bo, label: "Bo"},
		"a new person":                      {root: bytes.Repeat([]byte{3}, 32), label: "Cy"},
	} {
		if err := share.CheckReader(readers, c.root, c.label, c.isConfirmed); !errors.Is(err, c.want) {
			t.Errorf("%s: error = %v, want %v", name, err, c.want)
		}
	}
}

func TestFindRoot_SkipsAClosedShareAndFindsTheShareOfAFileByItsFolder(t *testing.T) {
	roots := []share.Root{
		{ID: []byte{1}, Folder: "Food", IsClosed: true},
		{ID: []byte{2}, Folder: "Life/Plans"},
		{ID: []byte{3}, Folder: "Food"},
	}

	byFolder, isFolder := share.FindRoot(roots, "food/")
	byFile, isFile := share.FindRootOf(roots, "Life/Plans/Trip.md")
	closedFile, isClosed := share.FindRootOf(roots[:1], "Food/Soup.md")
	byID, isID := share.FindRootByID(roots, []byte{1})

	if !isFolder || byFolder.ID[0] != 3 {
		t.Errorf("share of the folder = %v (%v), want the open share 3", byFolder.ID, isFolder)
	}
	if !isFile || byFile.ID[0] != 2 {
		t.Errorf("share of the file = %v (%v), want share 2", byFile.ID, isFile)
	}
	if isClosed {
		t.Errorf("a file of a closed share belongs to share %v", closedFile.ID)
	}
	if !isID || !byID.IsClosed {
		t.Errorf("share by id = %+v (%v), want the closed share", byID, isID)
	}
	if got := share.ListFolders(roots); len(got) != 2 {
		t.Errorf("folders = %v, want the two open ones", got)
	}
}

func TestCleanName_RemovesSeparatorFromVaultName(t *testing.T) {
	for _, one := range []struct{ name, want string }{{"Food", "Food"}, {"a/b", "a_b"}, {"", "Shared"}, {"..", "Shared"}, {" Food ", "Food"}} {
		if got := share.CleanName(one.name); got != one.want {
			t.Errorf("CleanName(%q) = %q, want %q", one.name, got, one.want)
		}
	}
}

func TestKeys_RejectsShortKeyAndRoundTripsJSON(t *testing.T) {
	t.Parallel()
	short := share.Keys{{Epoch: 0, Key: []byte{1, 2, 3}}}
	if _, ok := short.Get(0); ok {
		t.Error("Get(0) = ok for short key, want false")
	}

	keys := share.Keys{}.Add(0, newKey(1)).Add(2, newKey(4))
	raw, err := keys.Encode()
	if err != nil {
		t.Fatalf("Encode() error = %v", err)
	}
	parsed, err := share.ParseKeys(raw)
	if err != nil {
		t.Fatalf("ParseKeys() error = %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("ParseKeys() len = %d, want 2", len(parsed))
	}
	if got, ok := parsed.Get(2); !ok || got != newKey(4) {
		t.Errorf("parsed.Get(2) = (%x, %v), want key 4", got, ok)
	}

	_, err = share.ParseKeys([]byte("{bad"))
	if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); !ok || syntaxErr == nil {
		t.Errorf("ParseKeys(invalid) error = %v, want wrapped *json.SyntaxError", err)
	}
}

func TestOwnerBody_ParseErrorAndReaderStates(t *testing.T) {
	t.Parallel()
	_, err := share.ParseOwnerBody([]byte("{bad"))
	if syntaxErr, ok := errors.AsType[*json.SyntaxError](err); !ok || syntaxErr == nil {
		t.Errorf("ParseOwnerBody(invalid) error = %v, want wrapped *json.SyntaxError", err)
	}

	active := share.Reader{Label: "Anna"}
	if got := active.GetState(); got != share.StateActive {
		t.Errorf("active Reader.GetState() = %q, want %q", got, share.StateActive)
	}
	removed := share.Reader{Label: "Bo", RemovedAt: time.Date(2026, time.November, 24, 9, 0, 0, 0, time.UTC)}
	if got := removed.GetState(); got != share.StateRemoved {
		t.Errorf("removed Reader.GetState() = %q, want %q", got, share.StateRemoved)
	}
}

func TestRoot_StateFingerprintHeadIDAndLookups(t *testing.T) {
	t.Parallel()
	if got := len(share.Root{}.HeadID); got != 32 {
		t.Errorf("len(Root.HeadID) = %d, want 32", got)
	}
	if got := (share.Root{Phase: share.PhaseCreated}).GetState(); got != share.StateCreating {
		t.Errorf("PhaseCreated GetState() = %q, want %q", got, share.StateCreating)
	}
	if got := (share.Root{Phase: share.PhaseActive}).GetState(); got != share.StateActive {
		t.Errorf("PhaseActive GetState() = %q, want %q", got, share.StateActive)
	}

	removedAt := time.Date(2026, time.November, 24, 9, 0, 0, 0, time.UTC)
	root := share.Root{
		Readers: []share.Reader{
			{Label: "Anna", Fingerprint: "FP-1", RemovedAt: removedAt},
			{Label: "Bo", Fingerprint: "FP-2"},
			{Label: "Cy", Fingerprint: "FP-3"},
		},
	}
	if _, ok := root.FindReaderByFingerprint("FP-1"); ok {
		t.Error("FindReaderByFingerprint(removed) = true, want false")
	}
	if got, ok := root.FindReaderByFingerprint("FP-2"); !ok || got.Label != "Bo" {
		t.Errorf("FindReaderByFingerprint(FP-2) = (%+v, %v), want Bo", got, ok)
	}
	if _, ok := root.FindReaderByFingerprint("MISSING"); ok {
		t.Error("FindReaderByFingerprint(missing) = true, want false")
	}

	roots := []share.Root{
		{ID: []byte{1}, Folder: "Life/Plans"},
		{ID: []byte{2}, Folder: "Food"},
	}
	if _, ok := share.FindRoot(roots, "Life"); ok {
		t.Error("FindRoot(parent prefix) = true, want false")
	}
	if _, ok := share.FindRoot(roots, "Food/Sub"); ok {
		t.Error("FindRoot(child path) = true, want false")
	}
	if _, ok := share.FindRoot(roots, "Other"); ok {
		t.Error("FindRoot(unrelated same depth) = true, want false")
	}
	if _, ok := share.FindRootOf(roots, "Unrelated/Note.md"); ok {
		t.Error("FindRootOf(unrelated) = true, want false")
	}
	if _, ok := share.FindRootByID(roots, []byte{99}); ok {
		t.Error("FindRootByID(missing) = true, want false")
	}
}

func TestSetReaderAndMarkRemoved(t *testing.T) {
	t.Parallel()
	anna := bytes.Repeat([]byte{1}, 32)
	bo := bytes.Repeat([]byte{2}, 32)
	cy := bytes.Repeat([]byte{3}, 32)
	earlier := time.Date(2026, time.November, 20, 8, 0, 0, 0, time.UTC)
	later := time.Date(2026, time.November, 24, 9, 0, 0, 0, time.UTC)

	initial := []share.Reader{
		{Root: anna, Label: "Anna"},
		{Root: bo, Label: "Bo"},
	}

	replaced := share.SetReader(initial, share.Reader{Root: anna, Label: "AnnaUpdated"})
	if len(replaced) != 2 || replaced[0].Label != "Bo" || replaced[1].Label != "AnnaUpdated" {
		t.Errorf("SetReader(replace) = %+v, want [Bo, AnnaUpdated]", replaced)
	}

	added := share.SetReader(initial, share.Reader{Root: cy, Label: "Cy"})
	if len(added) != 3 || added[2].Label != "Cy" {
		t.Errorf("SetReader(add) = %+v, want 3 readers ending with Cy", added)
	}

	oneRemoved := share.MarkReaderRemoved(initial, bo, later)
	if len(oneRemoved) != 2 || oneRemoved[0].Label != "Anna" || !oneRemoved[0].IsActive() ||
		oneRemoved[1].Label != "Bo" || !oneRemoved[1].RemovedAt.Equal(later) {
		t.Errorf("MarkReaderRemoved() = %+v, want Anna active and Bo removed at %v", oneRemoved, later)
	}
	if !initial[1].IsActive() {
		t.Error("MarkReaderRemoved mutated input slice")
	}

	mixed := []share.Reader{
		{Root: anna, Label: "Anna"},
		{Root: bo, Label: "Bo", RemovedAt: earlier},
	}
	allRemoved := share.MarkAllRemoved(mixed, later)
	if len(allRemoved) != 2 || allRemoved[0].Label != "Anna" || !allRemoved[0].RemovedAt.Equal(later) ||
		allRemoved[1].Label != "Bo" || !allRemoved[1].RemovedAt.Equal(earlier) {
		t.Errorf("MarkAllRemoved() = %+v, want Anna at %v and Bo kept at %v", allRemoved, later, earlier)
	}
}
