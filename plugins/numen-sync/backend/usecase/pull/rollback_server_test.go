package pull_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
)

// serving is a server that answers the first change request with the revisions it was given as a page ahead of the
// head, and every other request as the head server does.
type serving struct {
	stacktest.Revisions
	page *syncv1.GetChangesResponse
	used bool
}

func (s *serving) GetChanges(ctx context.Context, vaultID []byte, since uint64, limit uint32) (*syncv1.GetChangesResponse, error) {
	if s.used {
		return s.Revisions.GetChanges(ctx, vaultID, since, limit)
	}
	s.used = true
	return s.page, nil
}

func (p *pair) pullServing(t *testing.T, changes ...*syncv1.StoredRevision) {
	t.Helper()
	live, err := p.a.Cloud.GetChanges(t.Context(), p.vault.ID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	deps := p.b.PullDeps()
	deps.Revisions = cloud.NewRevisions(&serving{
		Revisions: p.b.Cloud,
		page: &syncv1.GetChangesResponse{
			Changes: changes, NextSeq: live.GetHeadSeq() + 1, HeadSeq: live.GetHeadSeq() + 1, RestoreEpochId: live.GetRestoreEpochId(),
		},
	})
	if _, err := deps.NewPullChanges(p.b.NewUploadFile()).Execute(t.Context(), ports.PullInput{VaultID: target, IsAuthor: trustAll}); err != nil {
		t.Fatal(err)
	}
}

func TestPullChanges_KeepsTheNoteWhenTheServerServesARemovalOfAnotherVault(t *testing.T) {
	p := newPair(t)
	first := p.push(t, "Draft.md", "draft", nil)
	p.pull(t, trustAll)
	public, err := p.a.Account.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	removal := &syncv1.Revision{
		VaultId: bytes.Repeat([]byte{7}, len(p.vault.ID)), FileId: first.FileID, ParentRev: first.RevID, Deleted: true,
		FileVersion: first.Record.Version + 1, PathHash: note.HashPath(p.vault.Key, "Draft.md"), AuthorDeviceSignKey: public.DeviceSignKey,
	}
	if removal.Signature, err = p.a.Account.SignAsDevice(t.Context(), syncprotocol.GetRevisionMessage(removal)); err != nil {
		t.Fatal(err)
	}
	id := syncprotocol.GetRevisionID(removal)
	head := p.a.ReadChanges(t, p.vault.ID)[0].GetSeq()

	p.pullServing(t, &syncv1.StoredRevision{Seq: head + 1, RevId: id[:], Revision: removal})

	if text, _ := p.b.ReadNote(target, "Draft.md"); text != "draft" {
		t.Errorf("note = %q, want draft kept: the removal belongs to another vault", text)
	}
}
