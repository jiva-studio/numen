package cloud

import (
	"context"
	"errors"
	"testing"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
)

// answeringRevisions is a server of revisions that keeps the batch of each commit and answers with fixed messages.
type answeringRevisions struct {
	committed []*syncv1.Revision
	commit    *syncv1.CommitRevisionsResponse
	page      *syncv1.GetChangesResponse
}

func (s *answeringRevisions) CommitRevisions(_ context.Context, _ []byte, revisions []*syncv1.Revision) (*syncv1.CommitRevisionsResponse, error) {
	s.committed = revisions
	return s.commit, nil
}

func (s *answeringRevisions) GetChanges(context.Context, []byte, uint64, uint32) (*syncv1.GetChangesResponse, error) {
	return s.page, nil
}

func TestRevisions_SendsNoRevisionForAnEmptySlotOfTheBatch(t *testing.T) {
	t.Parallel()
	server := &answeringRevisions{commit: &syncv1.CommitRevisionsResponse{Committed: true}}

	if _, err := NewRevisions(server).Commit(t.Context(), []byte("vault"), []*note.Revision{nil}); err != nil {
		t.Fatal(err)
	}

	if len(server.committed) != 1 || server.committed[0] != nil {
		t.Errorf("committed batch = %v, want one empty slot", server.committed)
	}
}

func TestRevisions_ReadsAConflictWithoutAHeadAndAStoredRevisionWithoutABody(t *testing.T) {
	t.Parallel()
	server := &answeringRevisions{commit: &syncv1.CommitRevisionsResponse{
		Conflicts: []*syncv1.Conflict{{FileId: []byte("file")}},
		Revisions: []*syncv1.StoredRevision{{RevId: []byte("rev"), Seq: 3}},
	}}

	result, err := NewRevisions(server).Commit(t.Context(), []byte("vault"), nil)

	if err != nil || len(result.Conflicts) != 1 || len(result.Revisions) != 1 {
		t.Fatalf("Commit = %+v, %v, want one conflict and one stored revision", result, err)
	}
	if result.Conflicts[0].Head != nil {
		t.Errorf("head of the conflict = %+v, want none", result.Conflicts[0].Head)
	}
	if stored := result.Revisions[0]; stored.Revision != nil || string(stored.ID) != "rev" || stored.Seq != 3 {
		t.Errorf("stored revision = %+v, want rev at seq 3 without a body", stored)
	}
}

func TestRevisions_ReadsAPageOfChanges(t *testing.T) {
	t.Parallel()
	server := &answeringRevisions{page: &syncv1.GetChangesResponse{NextSeq: 9, HasMore: true}}

	page, err := NewRevisions(server).GetPage(t.Context(), []byte("vault"), 0, 10)

	if err != nil || page.NextSeq != 9 || !page.HasMore {
		t.Errorf("GetPage = %+v, %v, want the page up to 9 with more after it", page, err)
	}
}

func TestRevisionFormat_RefusesAPageWithMoreToComeThatDoesNotAdvance(t *testing.T) {
	t.Parallel()
	for _, next := range []uint64{4, 5} {
		if err := (RevisionFormat{}).CheckPage(1, 5, next, true); !errors.Is(err, note.ErrPageStuck) {
			t.Errorf("CheckPage(since 5, next %d) = %v, want ErrPageStuck", next, err)
		}
	}
	if err := (RevisionFormat{}).CheckPage(1, 5, 6, true); err != nil {
		t.Errorf("CheckPage(since 5, next 6) = %v, want nil", err)
	}
	if err := (RevisionFormat{}).CheckPage(1, 5, 5, false); err != nil {
		t.Errorf("CheckPage of the last page = %v, want nil", err)
	}
}
