package pull_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull"
)

// stuckRevisions answers every read with more to come and the position it was asked for, and ends the stream after maxCalls so a
// pull that trusts it returns instead of looping.
type stuckRevisions struct {
	ports.RevisionReader
	calls int
}

const maxCalls = 5

func (s *stuckRevisions) GetPage(ctx context.Context, vaultID []byte, since uint64, _ uint32) (note.RevisionPage, error) {
	s.calls++
	live, err := s.RevisionReader.GetPage(ctx, vaultID, 0, 0)
	if err != nil {
		return note.RevisionPage{}, err
	}
	if s.calls > maxCalls {
		return note.RevisionPage{NextSeq: since, HeadSeq: since, HasMore: false, RestoreEpochID: live.RestoreEpochID}, nil
	}
	return note.RevisionPage{
		NextSeq: since, HeadSeq: since, HasMore: true, RestoreEpochID: live.RestoreEpochID,
	}, nil
}

func TestPullChanges_AServerThatSendsMoreAndNeverAdvancesTheCursorEndsThePull(t *testing.T) {
	p := newPair(t)
	deps := p.b.PullDeps()
	stuck := &stuckRevisions{RevisionReader: deps.Revisions}
	deps.Revisions = stuck

	_, err := pull.NewPullChanges(deps).Execute(t.Context(), ports.PullInput{VaultID: target, IsAuthor: trustAll})

	if !errors.Is(err, note.ErrPageStuck) {
		t.Fatalf("error = %v, want ErrPageStuck", err)
	}
	if stuck.calls != 1 {
		t.Errorf("asked %d times, want once: the first page already shows the cursor stuck", stuck.calls)
	}
}
