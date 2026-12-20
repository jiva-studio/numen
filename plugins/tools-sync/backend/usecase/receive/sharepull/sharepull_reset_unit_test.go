package sharepull

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

type resetVault struct {
	kept, gone, edited []byte
	keptBody           []byte
}

func newResetVault(h *pullHarness) resetVault {
	vault := resetVault{
		kept: bytes.Repeat([]byte{1}, 16), gone: bytes.Repeat([]byte{2}, 16), edited: bytes.Repeat([]byte{3}, 16),
		keptBody: []byte("Lentil soup: lentils, onion, cumin."),
	}
	goneBody := []byte("Pancakes: flour, milk, eggs.")
	h.files.Data["Soup.md"] = vault.keptBody
	h.files.Data["Pancakes.md"] = goneBody
	h.files.Data["Bread.md"] = []byte("Bread: flour, water, salt, and a note of my own.")
	h.records.Records = []transfer.FileRecord{
		newPulledRecord(vault.kept, "Soup.md", note.Hash(vault.keptBody), bytes.Repeat([]byte{0x11}, 32)),
		newPulledRecord(vault.gone, "Pancakes.md", note.Hash(goneBody), bytes.Repeat([]byte{0x12}, 32)),
		newPulledRecord(vault.edited, "Bread.md", note.Hash([]byte("Bread: flour, water, salt.")), bytes.Repeat([]byte{0x13}, 32)),
	}
	h.links.link.ServerSeq = 40
	return vault
}

func TestPullShare_ResetListsTheShareAgainAndRemovesFilesItNoLongerHas(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	vault := newResetVault(h)
	soup := h.makeShareChange(t, 5, vault.kept, bytes.Repeat([]byte{0xc1}, 16), "Soup.md", vault.keptBody, 1, 0, h.epochKey0)
	h.shares.pages = []note.SharePage{
		{Changes: nil, NextSeq: 40, HasMore: false, IsReset: true},
		{Changes: []*note.SharedRevision{soup}, NextSeq: 90, HasMore: false},
	}

	result, err := h.uc.Execute(t.Context(), testPullVault)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !slices.Equal(h.shares.pageSinces, []uint64{40, 0}) {
		t.Fatalf("pages read after = %v, want [40 0]", h.shares.pageSinces)
	}
	if !slices.Equal(h.notes.Removed, []string{"Pancakes.md"}) {
		t.Fatalf("removed = %v, want [Pancakes.md]", h.notes.Removed)
	}
	if _, isKept := h.files.Data["Bread.md"]; !isKept || !slices.Equal(result.Conflicts, []string{"Bread.md"}) {
		t.Fatalf("Bread.md kept = %v, conflicts = %v, want the edited file kept and reported", isKept, result.Conflicts)
	}
	if len(h.records.Records) != 1 || !bytes.Equal(h.records.Records[0].FileID, vault.kept) {
		t.Fatalf("records = %+v, want only Soup.md", h.records.Records)
	}
	if h.links.link.ServerSeq != 90 {
		t.Fatalf("cursor = %d, want 90, the end of the listing", h.links.link.ServerSeq)
	}
}

func TestPullShare_ResetReadsEveryPageOfTheListingBeforeItRemoves(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	vault := newResetVault(h)
	soup := h.makeShareChange(t, 5, vault.kept, bytes.Repeat([]byte{0xc1}, 16), "Soup.md", vault.keptBody, 1, 0, h.epochKey0)
	bread := h.makeShareChange(t, 70, vault.edited, bytes.Repeat([]byte{0xc3}, 16), "Bread.md", []byte("Bread: flour, water, salt."), 2, 0, h.epochKey0)
	h.shares.pages = []note.SharePage{
		{Changes: nil, NextSeq: 40, HasMore: false, IsReset: true},
		{Changes: []*note.SharedRevision{soup}, NextSeq: 5, HasMore: true},
		{Changes: []*note.SharedRevision{bread}, NextSeq: 90, HasMore: false},
	}

	if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if !slices.Equal(h.shares.pageSinces, []uint64{40, 0, 5}) {
		t.Fatalf("pages read after = %v, want [40 0 5]", h.shares.pageSinces)
	}
	if !slices.Equal(h.notes.Removed, []string{"Pancakes.md"}) {
		t.Fatalf("removed = %v, want [Pancakes.md]", h.notes.Removed)
	}
	if len(h.records.Records) != 2 {
		t.Fatalf("records = %+v, want Soup.md and Bread.md", h.records.Records)
	}
}

func TestPullShare_ResetStoppedByTheServerRemovesNothingAndKeepsTheCursor(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	vault := newResetVault(h)
	h.files.Data["Soup.md"] = []byte("Lentil soup, older.")
	h.records.Records[0] = newPulledRecord(vault.kept, "Soup.md", note.Hash([]byte("Lentil soup, older.")), bytes.Repeat([]byte{0x11}, 32))
	soup := h.makeShareChange(t, 5, vault.kept, bytes.Repeat([]byte{0xc1}, 16), "Soup.md", vault.keptBody, 2, 0, h.epochKey0)
	h.shares.blobErr = domainshare.RateLimitedError{RetryAfter: time.Minute}
	h.shares.pages = []note.SharePage{
		{Changes: nil, NextSeq: 40, HasMore: false, IsReset: true},
		{Changes: []*note.SharedRevision{soup}, NextSeq: 90, HasMore: false},
	}

	if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if len(h.notes.Removed) != 0 || len(h.records.Records) != 3 {
		t.Fatalf("removed = %v, records = %d, want nothing removed", h.notes.Removed, len(h.records.Records))
	}
	if h.links.link.ServerSeq != 40 {
		t.Fatalf("cursor = %d, want 40, so the next pull lists the share again", h.links.link.ServerSeq)
	}
}

func TestPullShare_ResetWithAFailedPageRemovesNothingAndKeepsTheCursor(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	newResetVault(h)
	h.shares.pages = []note.SharePage{{Changes: nil, NextSeq: 40, HasMore: false, IsReset: true}}
	h.shares.pageErr, h.shares.pageErrAt = errFakePullBoom, 2

	if _, err := h.uc.Execute(t.Context(), testPullVault); err == nil {
		t.Fatal("Execute() error = nil, want the failure of the listing")
	}
	if len(h.notes.Removed) != 0 || len(h.records.Records) != 3 || h.links.link.ServerSeq != 40 {
		t.Fatalf("removed = %v, records = %d, cursor = %d, want nothing changed", h.notes.Removed, len(h.records.Records), h.links.link.ServerSeq)
	}
}

func TestPullShare_ResetKeepsAFileTheOwnerRecreatedAtTheSamePath(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	vault := newResetVault(h)
	recreated := bytes.Repeat([]byte{4}, 16)
	soup := h.makeShareChange(t, 5, vault.kept, bytes.Repeat([]byte{0xc1}, 16), "Soup.md", vault.keptBody, 1, 0, h.epochKey0)
	pancakes := h.makeShareChange(t, 60, recreated, bytes.Repeat([]byte{0xc4}, 16), "Pancakes.md", h.files.Data["Pancakes.md"], 1, 0, h.epochKey0)
	h.shares.pages = []note.SharePage{
		{Changes: nil, NextSeq: 40, HasMore: false, IsReset: true},
		{Changes: []*note.SharedRevision{soup, pancakes}, NextSeq: 90, HasMore: false},
	}

	if _, err := h.uc.Execute(t.Context(), testPullVault); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if slices.Contains(h.notes.Removed, "Pancakes.md") {
		t.Fatalf("removed = %v, want Pancakes.md kept: the listing names it under its new id", h.notes.Removed)
	}
	if _, isKept := h.files.Data["Pancakes.md"]; !isKept {
		t.Fatal("Pancakes.md was deleted")
	}
	ids := make([][]byte, 0, len(h.records.Records))
	for _, record := range h.records.Records {
		ids = append(ids, record.FileID)
	}
	if len(ids) != 2 || !slices.ContainsFunc(ids, func(id []byte) bool { return bytes.Equal(id, recreated) }) || slices.ContainsFunc(ids, func(id []byte) bool { return bytes.Equal(id, vault.gone) }) {
		t.Fatalf("record ids = %x, want Soup.md and the new id of Pancakes.md", ids)
	}
}

func TestPullShare_ResetKeepsAFileAtAPathTheListingNamesUnderAConflict(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	vault := newResetVault(h)
	recreated := bytes.Repeat([]byte{4}, 16)
	soup := h.makeShareChange(t, 5, vault.kept, bytes.Repeat([]byte{0xc1}, 16), "Soup.md", vault.keptBody, 1, 0, h.epochKey0)
	pancakes := h.makeShareChange(t, 60, recreated, bytes.Repeat([]byte{0xc4}, 16), "Pancakes.md", []byte("Pancakes: flour, milk, eggs, sugar."), 1, 0, h.epochKey0)
	h.shares.pages = []note.SharePage{
		{Changes: nil, NextSeq: 40, HasMore: false, IsReset: true},
		{Changes: []*note.SharedRevision{soup, pancakes}, NextSeq: 90, HasMore: false},
	}

	result, err := h.uc.Execute(t.Context(), testPullVault)
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if slices.Contains(h.notes.Removed, "Pancakes.md") {
		t.Fatalf("removed = %v, want Pancakes.md kept: the listing names its path", h.notes.Removed)
	}
	if !bytes.Equal(h.files.Data["Pancakes.md"], []byte("Pancakes: flour, milk, eggs.")) {
		t.Fatalf("Pancakes.md = %q, want the local note as it was", h.files.Data["Pancakes.md"])
	}
	if !slices.Contains(result.Conflicts, "Pancakes.md") {
		t.Fatalf("conflicts = %v, want Pancakes.md reported", result.Conflicts)
	}
}

func TestPullShare_ResetRemovesTheOtherAbsentFilesWhenOneFails(t *testing.T) {
	t.Parallel()
	h := newPullHarness(t)
	vault := newResetVault(h)
	tea := bytes.Repeat([]byte{5}, 16)
	teaBody := []byte("Tea: water, leaves.")
	h.files.Data["Tea.md"] = teaBody
	h.records.Records = append(h.records.Records, newPulledRecord(tea, "Tea.md", note.Hash(teaBody), bytes.Repeat([]byte{0x14}, 32)))
	h.files.ReadErr = map[string]error{"Pancakes.md": errFakePullBoom}
	soup := h.makeShareChange(t, 5, vault.kept, bytes.Repeat([]byte{0xc1}, 16), "Soup.md", vault.keptBody, 1, 0, h.epochKey0)
	h.shares.pages = []note.SharePage{
		{Changes: nil, NextSeq: 40, HasMore: false, IsReset: true},
		{Changes: []*note.SharedRevision{soup}, NextSeq: 90, HasMore: false},
	}

	if _, err := h.uc.Execute(t.Context(), testPullVault); err == nil {
		t.Fatal("Execute() error = nil, want the failure of Pancakes.md")
	}
	if !slices.Contains(h.notes.Removed, "Tea.md") {
		t.Fatalf("removed = %v, want Tea.md removed past the failure of Pancakes.md", h.notes.Removed)
	}
	if !slices.ContainsFunc(h.records.Records, func(r transfer.FileRecord) bool { return bytes.Equal(r.FileID, vault.gone) }) {
		t.Fatalf("records = %+v, want the record of Pancakes.md kept for the next reset", h.records.Records)
	}
	if h.links.link.ServerSeq != 40 {
		t.Fatalf("cursor = %d, want 40, so the next pull lists the share again", h.links.link.ServerSeq)
	}
}
