package pull

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/apply"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/declared"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/page"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/report"
)

// maxVersionStep is the most a version may rise above the known version of its file.
const maxVersionStep = 1 << 24

// worldRuns builds the pieces of each pull over the fakes of the world.
type worldRuns struct {
	w *pulltest.World
}

func (b worldRuns) Build(state RunState) RunParts {
	b.w.BuildOver(state.Link, state.Records, state.Progress)
	pages := page.New(b.w.Revisions, b.w.Format, b.w.State, page.Parts{
		Vault: state.Input.VaultID, Remote: state.Remote, Link: state.Link, Progress: state.Progress,
	})
	b.w.Declared = state.Declared
	applier := apply.NewDeclaredFirst(b.w.NewApplier(), apply.DeclaredParts{
		Verifier: b.w.Verifier, Records: b.w.Records, Declared: state.Declared,
	})
	return RunParts{Pages: pages, Applier: applier, Removals: b.w.NewRemovals(), Report: b.w.Report}
}

// keptUploads keeps every upload.
type keptUploads struct{}

func (keptUploads) DropNewFiles(context.Context, domain.VaultID, []byte, []transfer.FileRecord) error {
	return nil
}

func newDeps(w *pulltest.World) Deps {
	return Deps{
		Crypto: w.Crypto, State: w.State, Unrestored: w.State, Downloads: w.Downloads, Uploads: keptUploads{}, Clock: w.Clock, Runs: worldRuns{w: w},
		Declared: declared.NewActivateEntries(declared.Deps{Data: w.Data, Host: w.Host, Records: w.State, Health: w.Health}),
	}
}

func execute(t *testing.T, w *pulltest.World) (restore.PullResult, error) {
	t.Helper()
	return NewPullChanges(newDeps(w)).Execute(t.Context(), w.Input)
}

func newRun(w *pulltest.World, link *vaultlink.Link) *run {
	state := RunState{
		Input: w.Input, Remote: w.Remote, Link: link, Keys: nil, Unrestored: nil,
		Records: transfer.NewTable(slices.Clone(w.State.Records)), Progress: restore.NewProgress(),
	}
	return &run{
		state: w.State, uploads: keptUploads{}, clock: w.Clock, vault: pulltest.Vault, remote: w.Remote, link: link, records: state.Records,
		progress: state.Progress, parts: worldRuns{w: w}.Build(state),
	}
}

func TestExecute_ReturnsTheErrorsOfReadingTheVault(t *testing.T) {
	readLinkErr, readRecordsErr, openErr := errors.New("read link failed"), errors.New("read records failed"), errors.New("open key failed")
	cases := []struct {
		name  string
		set   func(w *pulltest.World)
		check func(err error) bool
	}{
		{name: "link", set: func(w *pulltest.World) { w.State.ReadLinkErr = readLinkErr }, check: func(err error) bool { return errors.Is(err, readLinkErr) }},
		{name: "records", set: func(w *pulltest.World) { w.State.ReadRecordsErr = readRecordsErr }, check: func(err error) bool { return errors.Is(err, readRecordsErr) }},
		{name: "remote id", set: func(w *pulltest.World) { w.State.Link.RemoteVaultID = "not-valid-hex" }, check: func(err error) bool {
			return err != nil && strings.Contains(err.Error(), "read the remote id of the link")
		}},
		{name: "keys", set: func(w *pulltest.World) { w.Crypto.OpenErr = openErr }, check: func(err error) bool { return errors.Is(err, openErr) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := pulltest.NewWorld(t)
			tc.set(w)
			if _, err := execute(t, w); !tc.check(err) {
				t.Fatalf("Execute() err = %v", err)
			}
		})
	}
}

func TestExecute_ReturnsTheErrorOfTheSweepBeforeReadingPages(t *testing.T) {
	w := pulltest.NewWorld(t)
	wantErr := errors.New("sweep failed")
	w.Downloads.SweepErr = wantErr

	if _, err := execute(t, w); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() err = %v, want %v", err, wantErr)
	}
	if w.Revisions.Calls != 0 {
		t.Errorf("pages read = %d, want 0", w.Revisions.Calls)
	}
}

func TestExecute_ReadsEveryPageAndSavesThePosition(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Link.ServerSeq, w.State.Link.HighSeq = 5, 5
	rev1, _ := w.MakeRevision(t, 6, pulltest.MakeFileID(1), 1, "one.md", []byte("one"))
	rev2, _ := w.MakeRevision(t, 8, pulltest.MakeFileID(2), 1, "two.md", []byte("two"))
	w.Revisions.Pages = []note.RevisionPage{
		{Changes: []*note.StoredRevision{rev1}, NextSeq: 6, HasMore: true, HeadSeq: 8},
		{Changes: []*note.StoredRevision{rev2}, NextSeq: 8, HasMore: false, HeadSeq: 8},
	}

	res, err := execute(t, w)
	if err != nil {
		t.Fatalf("Execute() err = %v, want nil", err)
	}
	if res.Verdict != restore.Same || !slices.Equal(res.Applied, []string{"one.md", "two.md"}) {
		t.Errorf("result = (%v, %v), want (Same, [one.md two.md])", res.Verdict, res.Applied)
	}
	if !slices.Equal(w.Revisions.Since, []uint64{5, 6}) {
		t.Errorf("pages read after %v, want [5 6]", w.Revisions.Since)
	}
	if len(w.Format.PageChecks) != 1 || w.Format.PageChecks[0] != (pulltest.PageCheck{Pages: 1, Since: 5, Next: 6, HasMore: true}) {
		t.Errorf("page checks = %+v, want [{1 5 6 true}]", w.Format.PageChecks)
	}
	if w.State.Link.ServerSeq != 8 || w.State.Link.HighSeq != 8 {
		t.Errorf("link = (ServerSeq=%d, HighSeq=%d), want (8, 8)", w.State.Link.ServerSeq, w.State.Link.HighSeq)
	}
	if w.Downloads.SweepCalls != 1 {
		t.Errorf("sweeps = %d, want 1", w.Downloads.SweepCalls)
	}
	wantCleared := []string{healthkey.Create(report.KeyUnsaved, "v1"), healthkey.Create(report.KeyDownloadFailed, "v1"), report.KeyRollback, healthkey.Create(report.KeyVersionJump, "v1")}
	if !slices.Equal(w.Health.Cleared, wantCleared) {
		t.Errorf("health cleared = %v, want %v", w.Health.Cleared, wantCleared)
	}
}

func TestExecute_WritesTheRecordOfANotePulledBeforeAFailure(t *testing.T) {
	w := pulltest.NewWorld(t)
	list, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Shopping list.md", []byte("milk"))
	plan, _ := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 1, "Plan.md", []byte("tea"))
	w.Revisions.Pages = []note.RevisionPage{{Changes: []*note.StoredRevision{list, plan}, NextSeq: 2, HeadSeq: 2}}
	errDisk := errors.New("the disk cannot be read")
	w.Files.StatErr["Plan.md"] = errDisk

	if _, err := execute(t, w); !errors.Is(err, errDisk) {
		t.Fatalf("Execute() err = %v, want %v", err, errDisk)
	}

	if got := w.State.Records; len(got) != 1 || got[0].BaseHash != meta.Hash {
		t.Errorf("records = %+v, want Shopping list.md with its text as the base", got)
	}
	if w.State.Link.ServerSeq != 0 {
		t.Errorf("ServerSeq = %d, want 0: the next pull reads the page again", w.State.Link.ServerSeq)
	}
}

func TestExecute_StopsWhenThePageCheckFails(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Revisions.Pages = []note.RevisionPage{{NextSeq: 0, HasMore: true, HeadSeq: 10}}
	w.Format.CheckPageErr = note.ErrPageStuck

	if _, err := execute(t, w); !errors.Is(err, note.ErrPageStuck) {
		t.Fatalf("Execute() err = %v, want ErrPageStuck", err)
	}
}

func TestExecute_AppliesNothingWhenTheServerChanged(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Link.RestoreEpochID = []byte("epoch-1")
	w.State.Link.HighSeq = 2
	w.Revisions.Pages = []note.RevisionPage{{RestoreEpochID: []byte("epoch-2"), HeadSeq: 99, NextSeq: 99}}

	res, err := execute(t, w)
	if err != nil {
		t.Fatalf("Execute() err = %v, want nil", err)
	}
	if res.Verdict != restore.Changed || !bytes.Equal(res.EpochID, []byte("epoch-2")) {
		t.Errorf("result = (%v, %q), want (Changed, epoch-2)", res.Verdict, res.EpochID)
	}
	if w.State.UpdateLinkCalls != 0 || len(w.Health.Cleared) != 0 {
		t.Errorf("link updates = %d, health cleared = %v, want none", w.State.UpdateLinkCalls, w.Health.Cleared)
	}
}

func TestExecute_AppliesNothingWhenTheServerWentBack(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Link.ServerSeq, w.State.Link.HighSeq = 2, 10
	w.Revisions.Pages = []note.RevisionPage{{HeadSeq: 9, NextSeq: 9}}

	res, err := execute(t, w)
	if err != nil {
		t.Fatalf("Execute() err = %v, want nil", err)
	}
	if res.Verdict != restore.WentBack || w.State.UpdateLinkCalls != 0 {
		t.Errorf("verdict = %v, link updates = %d, want WentBack and none", res.Verdict, w.State.UpdateLinkCalls)
	}
}

func TestExecute_ReadsTheWholeLogAfterAResetAndForgetsTheFilesItLacks(t *testing.T) {
	w := pulltest.NewWorld(t)
	kept, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "kept.md", []byte("kept"))
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(2), Path: "gone.md", BaseHash: "h2", Version: 3}}
	w.Revisions.Pages = []note.RevisionPage{
		{IsReset: true, HeadSeq: 5},
		{Changes: []*note.StoredRevision{kept}, NextSeq: 5, HasMore: false, HeadSeq: 5},
	}

	res, err := execute(t, w)
	if err != nil {
		t.Fatalf("Execute() err = %v, want nil", err)
	}
	if !slices.Equal(res.Applied, []string{"kept.md"}) || !slices.Equal(w.Revisions.Since, []uint64{0, 0}) {
		t.Errorf("applied = %v after %v, want [kept.md] after [0 0]", res.Applied, w.Revisions.Since)
	}
	if got := w.State.Link.GetFloor(pulltest.MakeFileID(2)); got != 3 {
		t.Errorf("floor of the forgotten file = %d, want 3", got)
	}
	if w.State.Link.ServerSeq != 5 {
		t.Errorf("ServerSeq = %d, want 5", w.State.Link.ServerSeq)
	}
	if w.State.UpdateLinkCalls != 2 {
		t.Errorf("link updates = %d, want 2: the highest position, then the position after the whole log", w.State.UpdateLinkCalls)
	}
}

func TestExecute_KeepsTheFilesAResetLacksInTheVault(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: "Plan.md", BaseHash: "h1", Version: 3}}
	w.Files.Stats["Plan.md"] = domain.FileStat{Path: "Plan.md", Hash: "h1"}
	w.Revisions.Pages = []note.RevisionPage{{IsReset: true, HeadSeq: 5}, {HeadSeq: 5, NextSeq: 5}}

	if _, err := execute(t, w); err != nil {
		t.Fatal(err)
	}

	if len(w.Transfers.Removals) != 0 || len(w.State.Records) != 0 {
		t.Errorf("removals = %+v, records = %+v, want the file left without a record", w.Transfers.Removals, w.State.Records)
	}
}

func TestExecute_KeepsTheRecordOfAListedFileWhoseHeadDoesNotVerify(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Input.IsAuthor = func([]byte) bool { return false }
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: "Plan.md", BaseHash: "h1", Version: 1}}
	head, _ := w.MakeRevision(t, 4, pulltest.MakeFileID(1), 2, "Plan.md", []byte("tea"))
	w.Revisions.Pages = []note.RevisionPage{{IsReset: true, HeadSeq: 5}, {Changes: []*note.StoredRevision{head}, HeadSeq: 5, NextSeq: 5}}

	res, err := execute(t, w)
	if err != nil {
		t.Fatal(err)
	}

	if res.Unverified != 1 || len(w.State.Records) != 1 || w.State.Records[0].Version != 1 {
		t.Errorf("unverified = %d, records = %+v, want 1 and the record unchanged", res.Unverified, w.State.Records)
	}
}

func TestExecute_KeepsANoteRestoredAfterItsRemovalInOnePull(t *testing.T) {
	for _, text := range []string{"milk", "bread"} {
		t.Run(text, func(t *testing.T) {
			w := pulltest.NewWorld(t)
			id, hash := pulltest.MakeFileID(1), note.Hash([]byte("milk"))
			w.State.Records = []transfer.FileRecord{{FileID: id, Path: "List.md", BaseHash: hash, HeadRev: []byte{1}, Version: 1}}
			w.Files.Stats["List.md"] = domain.FileStat{Path: "List.md", Size: 4, Hash: hash}
			restored, meta := w.MakeRevision(t, 9, id, 3, "List.md", []byte(text))
			w.Revisions.Pages = []note.RevisionPage{
				{Changes: []*note.StoredRevision{w.MakeRemoval(4, id, 2)}, NextSeq: 4, HeadSeq: 9, HasMore: true},
				{Changes: []*note.StoredRevision{restored}, NextSeq: 9, HeadSeq: 9},
			}

			if _, err := execute(t, w); err != nil {
				t.Fatal(err)
			}

			if len(w.Transfers.Removals) != 0 || w.Files.Stats["List.md"].Hash != meta.Hash {
				t.Errorf("removals = %+v, note = %+v, want the restored note", w.Transfers.Removals, w.Files.Stats["List.md"])
			}
			got := w.State.Records
			if len(got) != 1 || !bytes.Equal(got[0].HeadRev, restored.ID) || got[0].BaseHash != meta.Hash {
				t.Errorf("records = %+v, want the restored revision as the head", got)
			}
		})
	}
}

func TestExecute_WritesNoRecordsWhenTheServerHasNothingNew(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Link.ServerSeq, w.State.Link.HighSeq = 5, 5
	w.Revisions.Pages = []note.RevisionPage{{NextSeq: 5, HeadSeq: 5}}

	if _, err := execute(t, w); err != nil {
		t.Fatal(err)
	}

	if w.State.WriteRecordsCalls != 0 || w.State.UpdateLinkCalls != 0 {
		t.Errorf("records written %d times, link %d times, want none", w.State.WriteRecordsCalls, w.State.UpdateLinkCalls)
	}
}

func TestExecute_KeepsTheRecordsWhenTheServerIsRestoredBetweenTwoPagesOfTheListing(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Link.ServerSeq, w.State.Link.HighSeq, w.State.Link.RestoreEpochID = 2, 2, []byte("epoch-1")
	first, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "one.md", []byte("one"))
	w.State.Records = []transfer.FileRecord{
		{FileID: pulltest.MakeFileID(1), Path: "one.md", BaseHash: "h1", HeadRev: first.ID, Version: 1},
		{FileID: pulltest.MakeFileID(2), Path: "two.md", BaseHash: "h2", Version: 1},
	}
	w.Revisions.Pages = []note.RevisionPage{
		{IsReset: true, HeadSeq: 5, RestoreEpochID: []byte("epoch-1")},
		{Changes: []*note.StoredRevision{first}, HeadSeq: 5, NextSeq: 1, HasMore: true, RestoreEpochID: []byte("epoch-1")},
		{HeadSeq: 5, NextSeq: 5, RestoreEpochID: []byte("epoch-2")},
	}

	res, err := execute(t, w)

	if err != nil || res.Verdict != restore.Changed || !bytes.Equal(res.EpochID, []byte("epoch-2")) {
		t.Fatalf("Execute() = (%v, %q, %v), want (Changed, epoch-2, nil)", res.Verdict, res.EpochID, err)
	}
	if len(w.State.Records) != 2 || w.State.Link.ServerSeq != 2 {
		t.Errorf("records = %d, ServerSeq = %d, want both records and the position 2 for the recovery", len(w.State.Records), w.State.Link.ServerSeq)
	}
}

func TestExecute_KeepsTheRecordsWhenAStableListingRepeatsTheReset(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Link.ServerSeq, w.State.Link.HighSeq = 2, 2
	first, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "one.md", []byte("one"))
	second, _ := w.MakeRevision(t, 4, pulltest.MakeFileID(2), 1, "two.md", []byte("two"))
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: "one.md", BaseHash: "h1", HeadRev: first.ID, Version: 1}}
	w.Revisions.Pages = []note.RevisionPage{
		{IsReset: true, HeadSeq: 5},
		{Changes: []*note.StoredRevision{first}, HeadSeq: 5, NextSeq: 1, HasMore: true},
		{Changes: []*note.StoredRevision{second}, HeadSeq: 5, NextSeq: 5, IsReset: true},
	}

	if _, err := execute(t, w); err != nil {
		t.Fatal(err)
	}
	if w.State.Link.ServerSeq != 5 || !slices.Equal(w.Revisions.Since, []uint64{2, 0, 1}) {
		t.Errorf("cursor = %d, reads = %v, want 5 and [2 0 1]", w.State.Link.ServerSeq, w.Revisions.Since)
	}
	if len(w.State.Records) != 2 || w.State.Records[0].BaseHash != "h1" {
		t.Errorf("records = %+v, want the record of one.md unchanged and a record of two.md", w.State.Records)
	}
}

func TestExecute_ReadsTheListingOnceWhenANewerHeadHasNoReset(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Link.ServerSeq, w.State.Link.HighSeq = 2, 2
	first, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "one.md", []byte("one"))
	second, _ := w.MakeRevision(t, 6, pulltest.MakeFileID(2), 1, "two.md", []byte("two"))
	w.Revisions.Pages = []note.RevisionPage{
		{IsReset: true, HeadSeq: 5},
		{Changes: []*note.StoredRevision{first}, HeadSeq: 5, NextSeq: 1, HasMore: true},
		{Changes: []*note.StoredRevision{second}, HeadSeq: 6, NextSeq: 6},
	}

	if _, err := execute(t, w); err != nil {
		t.Fatal(err)
	}
	if w.State.Link.ServerSeq != 6 || len(w.State.Records) != 2 || !slices.Equal(w.Revisions.Since, []uint64{2, 0, 1}) {
		t.Errorf("cursor = %d, records = %d, reads = %v, want 6, 2, [2 0 1]", w.State.Link.ServerSeq, len(w.State.Records), w.Revisions.Since)
	}
}

func TestExecute_CountsARemovalOnceWhenTheListingRestarts(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Link.ServerSeq, w.State.Link.HighSeq = 2, 2
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: "a.md", BaseHash: "h1", HeadRev: []byte{1}, Version: 1}}
	w.Files.Stats["a.md"] = domain.FileStat{Path: "a.md", Hash: "h1"}
	removed := w.MakeRemoval(3, pulltest.MakeFileID(1), 2)
	w.Revisions.Pages = []note.RevisionPage{
		{IsReset: true, HeadSeq: 5},
		{Changes: []*note.StoredRevision{removed}, HeadSeq: 5, NextSeq: 3, HasMore: true},
		{IsReset: true, HeadSeq: 6, NextSeq: 6},
		{Changes: []*note.StoredRevision{removed}, HeadSeq: 6, NextSeq: 6},
	}

	if _, err := execute(t, w); err != nil {
		t.Fatal(err)
	}
	if len(w.Guard.Inputs) != 1 || len(w.Guard.Inputs[0].Candidates) != 1 {
		t.Errorf("guard inputs = %+v, want one input with one removal", w.Guard.Inputs)
	}
}

func TestExecute_RetriesFromTheSavedCursorAfterTheListingChangesTwice(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.State.Link.ServerSeq, w.State.Link.HighSeq = 2, 2
	first, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "one.md", []byte("one"))
	second, _ := w.MakeRevision(t, 3, pulltest.MakeFileID(2), 1, "two.md", []byte("two"))
	w.Revisions.Pages = []note.RevisionPage{
		{IsReset: true, HeadSeq: 5},
		{Changes: []*note.StoredRevision{first}, HeadSeq: 5, NextSeq: 1, HasMore: true},
		{IsReset: true, HeadSeq: 6, NextSeq: 6},
		{Changes: []*note.StoredRevision{second}, HeadSeq: 6, NextSeq: 3, HasMore: true},
		{IsReset: true, HeadSeq: 7, NextSeq: 7},
		{IsReset: true, HeadSeq: 7, NextSeq: 7},
		{Changes: []*note.StoredRevision{second}, HeadSeq: 7, NextSeq: 7},
	}

	if _, err := execute(t, w); !errors.Is(err, errListingChanged) {
		t.Fatalf("Execute() err = %v, want %v", err, errListingChanged)
	}
	if w.State.Link.ServerSeq != 2 || !slices.Equal(w.Revisions.Since, []uint64{2, 0, 1, 0, 3}) {
		t.Errorf("cursor = %d, reads = %v, want 2 and [2 0 1 0 3]", w.State.Link.ServerSeq, w.Revisions.Since)
	}

	if _, err := execute(t, w); err != nil {
		t.Fatalf("the next Execute() err = %v, want nil", err)
	}
	if w.State.Link.ServerSeq != 7 || len(w.State.Records) != 1 || !bytes.Equal(w.State.Records[0].FileID, pulltest.MakeFileID(2)) {
		t.Errorf("cursor = %d, records = %+v, want 7 and the record of two.md", w.State.Link.ServerSeq, w.State.Records)
	}
}

func TestExecute_ReturnsTheErrorOfReadingAPage(t *testing.T) {
	w := pulltest.NewWorld(t)
	wantErr := errors.New("network timeout")
	w.Revisions.Errs[0] = wantErr

	if _, err := execute(t, w); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() err = %v, want %v", err, wantErr)
	}
}

func TestExecute_ReturnsTheErrorOfSavingTheHighestPosition(t *testing.T) {
	w := pulltest.NewWorld(t)
	wantErr := errors.New("update link failed")
	w.State.UpdateLinkErr = wantErr
	w.Revisions.Pages = []note.RevisionPage{{HeadSeq: 7}}

	if _, err := execute(t, w); !errors.Is(err, wantErr) {
		t.Fatalf("Execute() err = %v, want %v", err, wantErr)
	}
}

func TestExecute_ReturnsTheErrorsOfReportingRollbacksAndJumps(t *testing.T) {
	w := pulltest.NewWorld(t)
	regRev, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "reg.md", []byte("reg"))
	jumpRev, _ := w.MakeRevision(t, 2, pulltest.MakeFileID(2), maxVersionStep+5, "jump.md", []byte("jump"))
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: "reg.md", BaseHash: "h1", Version: 2}}
	w.Revisions.Pages = []note.RevisionPage{{Changes: []*note.StoredRevision{regRev, jumpRev}, NextSeq: 2, HasMore: false, HeadSeq: 2}}
	reportErr := errors.New("health report failed")
	w.Health.ReportErr = reportErr

	if _, err := execute(t, w); !errors.Is(err, reportErr) {
		t.Fatalf("Execute() err = %v, want %v", err, reportErr)
	}
}

func TestSave_ReturnsTheErrorOfWritingTheRecords(t *testing.T) {
	w := pulltest.NewWorld(t)
	link := w.State.Link
	r := newRun(w, &link)
	writeErr := errors.New("write records failed")
	w.State.WriteRecordsErr = writeErr

	if err := r.save(t.Context()); !errors.Is(err, writeErr) {
		t.Fatalf("save() err = %v, want %v", err, writeErr)
	}
	if w.State.UpdateLinkCalls != 0 {
		t.Errorf("link updates = %d, want 0", w.State.UpdateLinkCalls)
	}
}

func TestSave_StopsBeforeTheFirstHeldChangeAndPrunesOldFloors(t *testing.T) {
	w := pulltest.NewWorld(t)
	now := time.Date(2026, time.May, 1, 12, 0, 0, 0, time.UTC)
	w.Clock.Time = now
	expired := vaultlink.CreateRetiredFile(pulltest.MakeFileID(10), 2, now.Add(-vaultlink.FloorRetention-time.Hour))
	fresh := vaultlink.CreateRetiredFile(pulltest.MakeFileID(11), 4, now.Add(-time.Hour))
	queued := transfer.FileRecord{FileID: pulltest.MakeFileID(1), Path: "a.md", BaseHash: "h1", HeadRev: []byte{1}, Version: 1}
	w.State.Records = []transfer.FileRecord{queued}
	w.Files.Stats["a.md"] = domain.FileStat{Path: "a.md", Hash: "h1"}
	w.State.Link.Retired = []vaultlink.RetiredFile{expired}
	link := w.State.Link
	link.Retired = []vaultlink.RetiredFile{fresh}
	r := newRun(w, &link)
	r.progress.Advance(30)
	r.progress.Hold(20)
	if err := w.Removals.Apply(t.Context(), w.MakeRemoval(12, queued.FileID, 2), queued, true); err != nil {
		t.Fatal(err)
	}

	if err := r.save(t.Context()); err != nil {
		t.Fatalf("save() err = %v", err)
	}
	if w.State.Link.ServerSeq != 11 {
		t.Errorf("ServerSeq = %d, want 11 (min of 30, 19, 11)", w.State.Link.ServerSeq)
	}
	if w.State.Link.GetFloor(pulltest.MakeFileID(10)) != 0 {
		t.Errorf("expired floor was not pruned")
	}
	if got := w.State.Link.GetFloor(pulltest.MakeFileID(11)); got != 4 {
		t.Errorf("fresh floor = %d, want 4", got)
	}
}

func TestFinish_ReturnsTheErrorsOfTheGuardTheReportAndTheBlobs(t *testing.T) {
	w := pulltest.NewWorld(t)
	link := w.State.Link
	guardErr := errors.New("guard failed")
	w.Guard.Err = guardErr
	if err := newRun(w, &link).finish(t.Context()); !errors.Is(err, guardErr) {
		t.Fatalf("finish(guard) = %v, want %v", err, guardErr)
	}

	w = pulltest.NewWorld(t)
	r := newRun(w, &link)
	w.Report.AddUnsaved("blocked.md")
	reportErr := errors.New("health report failed")
	w.Health.ReportErr = reportErr
	if err := r.finish(t.Context()); !errors.Is(err, reportErr) {
		t.Fatalf("finish(report) = %v, want %v", err, reportErr)
	}

	w = pulltest.NewWorld(t)
	r = newRun(w, &link)
	for path, failure := range map[string]error{"missing.md": note.ErrNoBlob, "corrupt.md": ErrCorruptBlob} {
		if err := w.Report.AddFailure(path, failure); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.finish(t.Context()); err != nil {
		t.Fatalf("finish(failures) = %v, want the pull to finish", err)
	}
	if item := w.Health.Reported[healthkey.Create(report.KeyDownloadFailed, string(pulltest.Vault))]; !strings.Contains(item.Detail, "corrupt.md") {
		t.Errorf("item = %+v, want the files shown", item)
	}
}

func TestFinish_SavesAfterSettlingTheRemovals(t *testing.T) {
	w := pulltest.NewWorld(t)
	queued := transfer.FileRecord{FileID: pulltest.MakeFileID(1), Path: "a.md", BaseHash: "h1", HeadRev: []byte{1}, Version: 1}
	w.State.Records = []transfer.FileRecord{queued}
	w.Files.Stats["a.md"] = domain.FileStat{Path: "a.md", Hash: "h1"}
	link := w.State.Link
	r := newRun(w, &link)
	r.progress.Advance(20)
	if err := w.Removals.Apply(t.Context(), w.MakeRemoval(12, queued.FileID, 2), queued, true); err != nil {
		t.Fatal(err)
	}

	if err := r.finish(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(w.Transfers.Removals) != 1 || len(w.State.Records) != 0 || w.State.Link.ServerSeq != 20 {
		t.Errorf("removals = %+v, records = %+v, ServerSeq = %d", w.Transfers.Removals, w.State.Records, w.State.Link.ServerSeq)
	}
}

func TestExecute_StopsThePositionBeforeTheRemovalsThatWaitForTheAnswer(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Guard.Verdict = transfer.Pause
	queued := transfer.FileRecord{FileID: pulltest.MakeFileID(1), Path: "a.md", BaseHash: "h1", HeadRev: []byte{1}, Version: 1}
	w.State.Records = []transfer.FileRecord{queued}
	w.Files.Stats["a.md"] = domain.FileStat{Path: "a.md", Hash: "h1"}
	w.Revisions.Pages = []note.RevisionPage{{Changes: []*note.StoredRevision{w.MakeRemoval(12, queued.FileID, 2)}, NextSeq: 12, HeadSeq: 12}}

	res, err := execute(t, w)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsComplete {
		t.Error("the pull is complete while a removal waits")
	}
	if len(w.Transfers.Removals) != 0 || len(w.State.Records) != 1 || w.State.Link.ServerSeq != 11 {
		t.Errorf("removals = %+v, records = %+v, ServerSeq = %d, want the file kept and the position before its removal",
			w.Transfers.Removals, w.State.Records, w.State.Link.ServerSeq)
	}
}

func TestExecute_IsCompleteOnlyWhenEveryChangeWasReadAndApplied(t *testing.T) {
	for name, tc := range map[string]struct {
		set  func(w *pulltest.World, page *note.RevisionPage)
		want bool
	}{
		"every change was applied": {set: func(*pulltest.World, *note.RevisionPage) {}, want: true},
		"nothing changed":          {set: func(_ *pulltest.World, page *note.RevisionPage) { page.Changes = nil }, want: true},
		"the server went back": {set: func(w *pulltest.World, page *note.RevisionPage) {
			w.State.Link.HighSeq, page.HeadSeq = 10, 9
		}},
		"the server holds more and the next page did not come": {set: func(w *pulltest.World, page *note.RevisionPage) {
			page.HasMore = true
			w.Format.CheckPageErr = note.ErrPageStuck
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := pulltest.NewWorld(t)
			plan, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Plan.md", []byte("tea"))
			page := note.RevisionPage{Changes: []*note.StoredRevision{plan}, NextSeq: 1, HeadSeq: 1}
			tc.set(w, &page)
			w.Revisions.Pages = []note.RevisionPage{page}

			res, err := execute(t, w)
			if err != nil && !errors.Is(err, note.ErrPageStuck) {
				t.Fatal(err)
			}

			if res.IsComplete != tc.want {
				t.Errorf("IsComplete = %v, want %v", res.IsComplete, tc.want)
			}
		})
	}
}
