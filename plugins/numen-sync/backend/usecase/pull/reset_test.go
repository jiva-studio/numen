package pull_test

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/unsaved"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/report"
)

const trash = ".trash/"

// away is a pair whose second computer pulled two notes, then the first computer removed "Shopping list" and
// the server forgot the removal.
type away struct {
	*pair
	shopping ports.CommitOutcome
	plan     ports.CommitOutcome
}

func newAway(t *testing.T) *away {
	t.Helper()
	p := newOwnPair(t)
	w := &away{pair: p, shopping: p.push(t, "Shopping list.md", "milk", nil), plan: p.push(t, "Plan.md", "tea", nil)}
	p.pull(t, trustAll)
	return w
}

func (w *away) forgetRemoval(t *testing.T, removed string, outcome ports.CommitOutcome) {
	t.Helper()
	w.a.CommitRemoval(t, w.vault, removed, outcome)
	w.own.ForgetRemovals(t)
}

func (w *away) sync(t *testing.T) {
	t.Helper()
	if err := w.b.Sync(t.Context(), target); err != nil {
		t.Fatal(err)
	}
}

func (w *away) countLiveNotes(t *testing.T) int {
	t.Helper()
	live := 0
	for _, stored := range w.a.ReadChanges(t, w.vault.ID) {
		if !stored.GetRevision().GetDeleted() {
			live++
		}
	}
	return live
}

func TestPullChanges_KeepsAnUnchangedNoteTheServerNoLongerHasOnAReset(t *testing.T) {
	w := newAway(t)
	w.forgetRemoval(t, "Shopping list.md", w.shopping)

	w.pull(t, trustAll)

	if text, isThere := w.b.ReadNote(target, "Shopping list.md"); !isThere || text != "milk" {
		t.Errorf("note = %q (there: %v), want milk kept: a listing that lacks a note is no signed removal", text, isThere)
	}
	if _, isThere := w.b.ReadNote(target, trash+"Shopping list.md"); isThere {
		t.Error("the note was moved to the trash")
	}
	if _, isThere := w.b.GetFileRow(t, target, "Shopping list.md"); isThere {
		t.Error("the record of a note the listing lacks is kept, so the next pass cannot send it as a new file")
	}
}

func TestPullChanges_KeepsANoteTheServerStillHasOnAReset(t *testing.T) {
	w := newAway(t)
	w.forgetRemoval(t, "Shopping list.md", w.shopping)
	before, _ := w.b.GetFileRow(t, target, "Plan.md")

	result := w.pull(t, trustAll)

	if text, _ := w.b.ReadNote(target, "Plan.md"); text != "tea" {
		t.Errorf("note Plan = %q, want tea", text)
	}
	after, isThere := w.b.GetFileRow(t, target, "Plan.md")
	if !isThere || !bytes.Equal(after.FileID, before.FileID) || after.BaseHash != before.BaseHash {
		t.Errorf("row = %+v (there: %v), want the row it had, %+v", after, isThere, before)
	}
	if len(result.Conflicts) != 0 {
		t.Errorf("conflicts = %v, want none", result.Conflicts)
	}
}

func TestPullChanges_QueuesAChangedNoteTheServerNoLongerHasAsANewFileOnAReset(t *testing.T) {
	w := newAway(t)
	w.b.WriteNote(target, "Shopping list.md", "bread")
	w.forgetRemoval(t, "Shopping list.md", w.shopping)

	w.pull(t, trustAll)

	if text, _ := w.b.ReadNote(target, "Shopping list.md"); text != "bread" {
		t.Errorf("note = %q, want bread kept", text)
	}
	row, isThere := w.b.GetFileRow(t, target, "Shopping list.md")
	if isThere && (len(row.FileID) != 0 && string(row.FileID) != "null" || row.BaseHash != "") {
		t.Errorf("row = %+v, want no file id and no base, so the pass sends it as a new file", row)
	}
}

func TestSyncPass_SendsAChangedNoteTheServerForgotAsANewNoteOnAReset(t *testing.T) {
	w := newAway(t)
	w.b.WriteNote(target, "Shopping list.md", "bread")
	w.forgetRemoval(t, "Shopping list.md", w.shopping)

	w.sync(t)

	if err := w.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	if text, _ := w.a.ReadNote(source, "Shopping list.md"); text != "bread" {
		t.Errorf("note on the first computer = %q, want bread", text)
	}
	if w.countLiveNotes(t) != 2 {
		t.Errorf("server holds %d live notes, want 2", w.countLiveNotes(t))
	}
}

func TestSyncPass_SendsANewNoteOfTheAwayComputerAfterAReset(t *testing.T) {
	w := newAway(t)
	w.b.WriteNote(target, "Ideas.md", "eggs")
	w.forgetRemoval(t, "Shopping list.md", w.shopping)

	w.sync(t)

	if err := w.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
	if text, _ := w.a.ReadNote(source, "Ideas.md"); text != "eggs" {
		t.Errorf("note on the first computer = %q, want eggs", text)
	}
	if text, isThere := w.b.ReadNote(target, "Ideas.md"); !isThere || text != "eggs" {
		t.Errorf("note on the away computer = %q (there: %v), want eggs kept", text, isThere)
	}
}

func TestSyncPass_SendsAnUnchangedNoteTheServerForgotBackAsANewNoteOnAReset(t *testing.T) {
	w := newAway(t)
	w.forgetRemoval(t, "Shopping list.md", w.shopping)

	w.sync(t)
	w.sync(t)

	if live := w.countLiveNotes(t); live != 2 {
		t.Errorf("server holds %d live notes, want 2 (the note without a signed removal is sent again, once)", live)
	}
}

func TestPullChanges_DropsTheRecordOfANoteThatIsNoLongerInTheFolderOnAReset(t *testing.T) {
	w := newAway(t)
	w.b.Vaults.With(target).Remove("Shopping list.md")
	w.forgetRemoval(t, "Shopping list.md", w.shopping)

	w.pull(t, trustAll)

	if _, isThere := w.b.GetFileRow(t, target, "Shopping list.md"); isThere {
		t.Error("the record of a note that is gone from both sides is kept")
	}
	if _, isThere := w.b.ReadNote(target, trash+"Shopping list.md"); isThere {
		t.Error("a note that was not there was moved to the trash")
	}
}

func TestPullChanges_NeverRemovesANoteThatHasNoRecordOnAReset(t *testing.T) {
	w := newAway(t)
	w.b.WriteNote(target, "Ideas.md", "eggs")
	w.forgetRemoval(t, "Shopping list.md", w.shopping)

	w.pull(t, trustAll)

	if text, isThere := w.b.ReadNote(target, "Ideas.md"); !isThere || text != "eggs" {
		t.Errorf("note Ideas = %q (there: %v), want eggs kept", text, isThere)
	}
}

func TestPullChanges_KeepsANoteWhoseHeadDoesNotVerifyOnAReset(t *testing.T) {
	w := newAway(t)
	old := commitAsAway(t, w, "Old.md", "oldtext")
	commitAsAway(t, w, "Kept.md", "keptext")
	w.pull(t, trustAll)
	w.forgetRemoval(t, "Old.md", old)
	awayKey := w.b.GetDeviceSignKey(t)

	result := w.pull(t, func(key []byte) bool { return bytes.Equal(key, awayKey) })

	if result.Unverified != 2 {
		t.Errorf("unverified = %d, want 2 for the two heads of the first computer", result.Unverified)
	}
	for _, path := range []string{"Shopping list.md", "Plan.md"} {
		if _, isThere := w.b.ReadNote(target, path); !isThere {
			t.Errorf("note %s was removed although its head did not verify", path)
		}
	}
	if _, isThere := w.b.ReadNote(target, "Old.md"); !isThere {
		t.Error("note Old was removed although the listing that lacks it carries no signed removal")
	}
}

func commitAsAway(t *testing.T, w *away, path, text string) ports.CommitOutcome {
	t.Helper()
	outcomes, err := commit.NewCommitRevisions(w.b.CommitDeps()).Execute(t.Context(), ports.CommitInput{
		Vault: w.vault, Files: []transfer.File{{Path: path, Content: []byte(text)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return outcomes[0]
}

func TestPullChanges_RemovesNothingWhenAResetOmitsMostOfTheNotes(t *testing.T) {
	p := newOwnPair(t)
	paths := []string{"A.md", "B.md", "C.md", "D.md", "E.md", "F.md"}
	outcomes := map[string]ports.CommitOutcome{}
	for _, path := range paths {
		outcomes[path] = p.push(t, path, "text of "+path, nil)
	}
	p.pull(t, trustAll)
	for _, path := range paths[:5] {
		p.a.CommitRemoval(t, p.vault, path, outcomes[path])
	}
	p.own.ForgetRemovals(t)

	p.pull(t, trustAll)

	for _, path := range paths {
		if text, isThere := p.b.ReadNote(target, path); !isThere || text != "text of "+path {
			t.Errorf("note %s = %q (there: %v), want it kept: the listing carries no signed removal", path, text, isThere)
		}
	}
	if p.b.HasItemKey(deletions.GetHealthKey(target)) {
		t.Error("paused removals were reported although nothing was queued for removal")
	}
}

func TestPullChanges_KeepsTheVersionOfANoteTheServerNoLongerHasAsAFloorOnAReset(t *testing.T) {
	w := newAway(t)
	w.forgetRemoval(t, "Shopping list.md", w.shopping)

	w.pull(t, trustAll)

	link := w.b.Link(t, target)
	if floor := link.GetFloor(w.shopping.FileID); floor < w.shopping.Record.Version || floor == 0 {
		t.Errorf("floor = %d, want at least the version %d the note had: an old signed revision must stay refused", floor, w.shopping.Record.Version)
	}
}

type issuedEpoch struct {
	id  []byte
	err error
}

func (p *pair) issueEpochOnNextChanges() <-chan issuedEpoch {
	issued := make(chan issuedEpoch, 1)
	p.server.RunAfterNext("/GetChanges", func() {
		id, err := p.own.TryCreateRestoreEpoch()
		issued <- issuedEpoch{id: id, err: err}
	})
	return issued
}

func takeEpoch(t *testing.T, issued <-chan issuedEpoch) []byte {
	t.Helper()
	select {
	case got := <-issued:
		if got.err != nil {
			t.Fatal(got.err)
		}
		return got.id
	default:
		t.Fatal("the server answered no listing page after which a restore epoch was issued")
		return nil
	}
}

func (p *pair) commitMany(t *testing.T, count int) {
	t.Helper()
	files := make([]transfer.File, count)
	for i := range files {
		files[i] = transfer.File{Path: fmt.Sprintf("n%03d.md", i), Content: []byte(fmt.Sprintf("note %d", i))}
	}
	if _, err := commit.NewCommitRevisions(p.a.CommitDeps()).Execute(t.Context(), ports.CommitInput{Vault: p.vault, Files: files}); err != nil {
		t.Fatal(err)
	}
}

func wantListingStopped(t *testing.T, w *away, result restore.PullResult, id []byte, before vaultlink.Link) {
	t.Helper()
	if result.Verdict != restore.Changed || !bytes.Equal(result.EpochID, id) {
		t.Errorf("result = verdict %v epoch %x, want Changed with the new epoch id %x", result.Verdict, result.EpochID, id)
	}
	if _, isThere := w.b.GetFileRow(t, target, "Shopping list.md"); !isThere {
		t.Error("the record of a note the interrupted listing lacks was dropped")
	}
	link := w.b.Link(t, target)
	if floor := link.GetFloor(w.shopping.FileID); floor != 0 {
		t.Errorf("floor = %d, want none: an interrupted listing retires no file", floor)
	}
	if link.ServerSeq != before.ServerSeq || len(link.RestoreEpochID) != 0 {
		t.Errorf("link = position %d epoch %x, want position %d and no epoch id", link.ServerSeq, link.RestoreEpochID, before.ServerSeq)
	}
}

func TestSyncPass_SendsANotePrunedBetweenListingPagesAgain(t *testing.T) {
	w := newAway(t)
	w.commitMany(t, 205)
	w.forgetRemoval(t, "Shopping list.md", w.shopping)
	// The reset answer starts the listing. The first page still names Plan.
	w.server.RunAfterNext("/GetChanges", func() {
		w.server.RunAfterNext("/GetChanges", func() {
			removed, err := commit.NewCommitRemovals(w.a.CommitDeps()).Execute(t.Context(), transfer.RemoveInput{
				Vault: w.vault, Records: []transfer.FileRecord{w.plan.Record},
			})
			if err != nil || len(removed) != 1 || removed[0].Status != transfer.Committed {
				t.Errorf("remove Plan = %+v, %v, want committed", removed, err)
				return
			}
			if err := w.own.TryForgetRemovals(); err != nil {
				t.Errorf("prune the removal: %v", err)
			}
		})
	})

	w.pull(t, trustAll)

	if text, ok := w.b.ReadNote(target, "Plan.md"); !ok || text != "tea" {
		t.Fatalf("Plan = %q, present %v, want tea kept", text, ok)
	}
	if _, ok := w.b.GetFileRow(t, target, "Plan.md"); ok {
		t.Fatal("the record of the pruned file is still marked as synced")
	}
	w.sync(t)
	if _, ok := w.b.GetFileRow(t, target, "Plan.md"); !ok {
		t.Error("the next sync did not send Plan again")
	}
}

func TestPullChanges_AppliesNothingWhenTheEpochChangesBeforeTheFirstPageOfAListing(t *testing.T) {
	w := newAway(t)
	w.push(t, "restored.md", "eggs", nil)
	w.forgetRemoval(t, "Shopping list.md", w.shopping)
	before := w.b.Link(t, target)
	issued := w.issueEpochOnNextChanges()

	result := w.pull(t, trustAll)

	id := takeEpoch(t, issued)
	wantListingStopped(t, w, result, id, before)
	if len(result.Applied) != 0 {
		t.Errorf("applied = %v, want none", result.Applied)
	}
	if _, isThere := w.b.ReadNote(target, "restored.md"); isThere {
		t.Error("a note of a listing page under the new epoch was written")
	}
}

func TestPullChanges_StopsAListingWhoseSecondPageCarriesANewEpoch(t *testing.T) {
	w := newAway(t)
	w.commitMany(t, 205)
	w.forgetRemoval(t, "Shopping list.md", w.shopping)
	before := w.b.Link(t, target)
	armed := make(chan (<-chan issuedEpoch), 1)
	w.server.RunAfterNext("/GetChanges", func() { armed <- w.issueEpochOnNextChanges() })

	result := w.pull(t, trustAll)

	var issued <-chan issuedEpoch
	select {
	case issued = <-armed:
	default:
		t.Fatal("the server gave no reset answer")
	}
	id := takeEpoch(t, issued)
	wantListingStopped(t, w, result, id, before)
	if _, isThere := w.b.ReadNote(target, "n204.md"); isThere {
		t.Error("a note of the second listing page, under the new epoch, was written")
	}
	if text, isThere := w.b.ReadNote(target, "n000.md"); !isThere || text != "note 0" {
		t.Errorf("note n000 = %q (there: %v), want note 0 from the first page, read under the known epoch", text, isThere)
	}
}

func (w *away) refuse(path string) {
	w.b.Vaults.With(target).RefuseWriting(path, errors.New("permission denied"))
}

func (w *away) lift(path string) {
	w.b.Vaults.With(target).RefuseWriting(path, nil)
}

func findUnsavedItem(c *synctest.Computer) (health.Item, bool) {
	at := slices.IndexFunc(c.Health.List(), func(item health.Item) bool {
		return item.Key == healthkey.Create(report.KeyUnsaved, string(target))
	})
	if at < 0 {
		return health.Item{}, false
	}
	return c.Health.List()[at], true
}

func wantUnsaved(t *testing.T, c *synctest.Computer, named, notNamed []string) {
	t.Helper()
	item, isThere := findUnsavedItem(c)
	if !isThere {
		t.Errorf("health items = %+v, want the unsaved warning of %v", c.Health.List(), named)
		return
	}
	if item.Text != unsaved.GetText(len(named)) {
		t.Errorf("text = %q, want %q", item.Text, unsaved.GetText(len(named)))
	}
	for _, path := range named {
		if !strings.Contains(item.Detail, path) {
			t.Errorf("detail = %q, want it to name %s", item.Detail, path)
		}
	}
	for _, path := range notNamed {
		if strings.Contains(item.Detail, path) {
			t.Errorf("detail = %q, want it not to name %s", item.Detail, path)
		}
	}
}

func readSeq(t *testing.T, w *away, fileID []byte) uint64 {
	t.Helper()
	for _, stored := range w.a.ReadChanges(t, w.vault.ID) {
		if bytes.Equal(stored.GetRevision().GetFileId(), fileID) {
			return stored.GetSeq()
		}
	}
	t.Fatalf("the server holds no revision of the file %x", fileID)
	return 0
}

func TestPullChanges_NamesAFileTheHostRefusesDuringAListing(t *testing.T) {
	w := newAway(t)
	blocked := w.push(t, "blocked.md", "milk", nil)
	w.push(t, "Other.md", "tea", nil)
	seq := readSeq(t, w, blocked.FileID)
	w.refuse("blocked.md")
	w.forgetRemoval(t, "Shopping list.md", w.shopping)

	w.pull(t, trustAll)

	wantUnsaved(t, w.b, []string{"blocked.md"}, nil)
	if text, isThere := w.b.ReadNote(target, "Other.md"); !isThere || text != "tea" {
		t.Errorf("note Other = %q (there: %v), want tea", text, isThere)
	}
	if link := w.b.Link(t, target); link.ServerSeq >= seq {
		t.Errorf("position = %d, want it below %d, the revision the host refused", link.ServerSeq, seq)
	}
}

func TestPullChanges_ClearsTheUnsavedWarningWhenAListingWritesTheFile(t *testing.T) {
	w := newAway(t)
	w.push(t, "blocked.md", "milk", nil)
	w.push(t, "Other.md", "tea", nil)
	w.refuse("blocked.md")
	w.forgetRemoval(t, "Shopping list.md", w.shopping)
	w.pull(t, trustAll)
	wantUnsaved(t, w.b, []string{"blocked.md"}, nil)
	w.lift("blocked.md")
	w.b.Clock.Advance(time.Hour)

	w.pull(t, trustAll)

	if text, isThere := w.b.ReadNote(target, "blocked.md"); !isThere || text != "milk" {
		t.Errorf("note blocked = %q (there: %v), want milk", text, isThere)
	}
	if item, isThere := findUnsavedItem(w.b); isThere {
		t.Errorf("unsaved warning = %+v, want it cleared", item)
	}
}

func TestPullChanges_NamesOnlyTheFileStillRefusedAfterAListing(t *testing.T) {
	w := newAway(t)
	w.push(t, "blocked.md", "milk", nil)
	w.push(t, "locked.md", "tea", nil)
	w.refuse("blocked.md")
	w.refuse("locked.md")
	w.forgetRemoval(t, "Shopping list.md", w.shopping)
	w.pull(t, trustAll)
	wantUnsaved(t, w.b, []string{"blocked.md", "locked.md"}, nil)
	w.lift("blocked.md")
	w.b.Clock.Advance(time.Hour)

	w.pull(t, trustAll)

	if text, isThere := w.b.ReadNote(target, "blocked.md"); !isThere || text != "milk" {
		t.Errorf("note blocked = %q (there: %v), want milk", text, isThere)
	}
	wantUnsaved(t, w.b, []string{"locked.md"}, []string{"blocked.md"})
	w.lift("locked.md")
	w.b.Clock.Advance(time.Hour)
	w.pull(t, trustAll)
	if text, isThere := w.b.ReadNote(target, "locked.md"); !isThere || text != "tea" {
		t.Errorf("note locked = %q (there: %v), want tea", text, isThere)
	}
	if item, isThere := findUnsavedItem(w.b); isThere {
		t.Errorf("unsaved warning = %+v, want it cleared", item)
	}
}

func TestPullChanges_ReturnsTheBlobErrorOfAListing(t *testing.T) {
	w := newAway(t)
	w.push(t, "Ideas.md", "eggs", nil)
	w.forgetRemoval(t, "Shopping list.md", w.shopping)
	w.server.SetBlobCorruption(true)

	_, err := w.b.PullDeps().NewPullChanges(w.b.NewUploadFile()).Execute(t.Context(), ports.PullInput{VaultID: target, IsAuthor: trustAll})

	if err != nil {
		t.Errorf("error = %v, want the pull to finish with the file held", err)
	}
	if !w.b.HasItemKey(healthkey.Create(report.KeyDownloadFailed, target)) {
		t.Errorf("health items = %+v, want the item of the file that could not be downloaded", w.b.Health.List())
	}
	if _, isThere := w.b.ReadNote(target, "Ideas.md"); isThere {
		t.Error("a note was written from a damaged blob")
	}
}
