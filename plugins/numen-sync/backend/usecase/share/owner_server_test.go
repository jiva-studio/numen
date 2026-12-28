package share_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
	usecase "github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share/readshares"
)

const (
	owned  domain.VaultID = "Test"
	folder string         = "Food"
)

// owner is a device that shares the folder of a synced vault with no files, over the real server.
type owner struct {
	c      *stacktest.Session
	host   *storetest.Host
	state  *stacktest.State
	vault  transfer.Vault
	shares *cloud.Shares
	deps   usecase.Deps
}

func newOwner(t *testing.T) *owner {
	t.Helper()
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	o := newOwnerOf(t, c, c.CreateVault(t))
	if err := usecase.NewCreateShare(o.deps).Execute(t.Context(), owned, folder); err != nil {
		t.Fatal(err)
	}
	return o
}

func newOwnerOf(t *testing.T, c *stacktest.Session, vault transfer.Vault) *owner {
	t.Helper()
	host := storetest.NewHost(owned)
	o := &owner{c: c, host: host, state: c.NewState(host), vault: vault, shares: cloud.NewShares(c.Cloud, c.Cloud), deps: usecase.Deps{}}
	sealed, _, err := vaultlink.SealKeys(t.Context(), c.Identity, o.vault.ID, []vaultlink.VaultKey{{Epoch: 0, Key: o.vault.Key[:]}})
	if err != nil {
		t.Fatal(err)
	}
	if err := o.state.WriteLink(t.Context(), owned, vaultlink.Link{RemoteVaultID: hex.EncodeToString(o.vault.ID), SealedKey: sealed}); err != nil {
		t.Fatal(err)
	}
	endpoint, err := hostcall.ReadVars(healthtest.NewHost(t).BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	revisions := cloud.NewRevisions(c.Cloud)
	o.deps = groups.Shares{
		Read: readshares.Deps{
			Shares: o.shares, OwnedShares: o.state, ShareFormat: cloud.ShareFormat{}, Crypto: c.Identity, Identity: c.Identity, Links: o.state,
			States: o.state, Positions: syncformat.New(), Codec: syncformat.New(), Random: rand.Reader,
		},
		ReaderChains: cloud.NewReaderChains(c.Cloud), Revisions: revisions, RevisionFormat: cloud.RevisionFormat{}, Metas: syncformat.New(), Entries: syncformat.New(),
		Chain: c.Cloud, Health: health.NewClient(endpoint), Describe: func(context.Context, error) (string, map[string]string) { return "error.unknown", nil }, Clock: c.Clock, Locker: o.state,
	}.NewShareDeps()
	return o
}

func (o *owner) addReader(t *testing.T, r *reader, label string) usecase.ReaderInvitation {
	t.Helper()
	invitation, err := usecase.NewAddReader(o.deps).Execute(t.Context(), r.getInput(t, label))
	if err != nil {
		t.Fatal(err)
	}
	return invitation
}

func (o *owner) removeReader(t *testing.T, fingerprint string) {
	t.Helper()
	if err := usecase.NewRemoveReader(o.deps).Execute(t.Context(), owned, folder, fingerprint); err != nil {
		t.Fatal(err)
	}
}

func (o *owner) readRoot(t *testing.T) domainshare.Root {
	t.Helper()
	root, err := o.deps.Reader.GetRoot(t.Context(), owned, folder, domainshare.ErrNotShared)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func (o *owner) appendRemoval(t *testing.T, root domainshare.Root, fingerprint string) bool {
	t.Helper()
	reader, isFound := root.FindReaderByFingerprint(fingerprint)
	if !isFound {
		t.Fatalf("the share has no reader %s", fingerprint)
	}
	draft, err := o.deps.Rotation.Prepare(t.Context(), root, reader.Root)
	if err != nil {
		t.Fatal(err)
	}
	entry, err := o.deps.Writer.Sign(t.Context(), owned, root.ID, root.Version+1, root.HeadID, draft)
	if err != nil {
		t.Fatal(err)
	}
	isCommitted, err := o.shares.AppendLogEntry(t.Context(), entry, draft.Seals, draft.ReaderRevokes)
	if err != nil {
		t.Fatal(err)
	}
	return isCommitted
}

func (o *owner) commitNote(t *testing.T, root domainshare.Root, path string) ports.CommitOutcome {
	t.Helper()
	outcomes, err := commit.NewCommitRevisions(o.c.NewUploads(o.host, o.state).NewCommitDeps()).Execute(t.Context(), ports.CommitInput{
		VaultID: owned, Vault: o.vault, Files: []transfer.File{{Path: path, Content: []byte("flour")}}, Shares: []domainshare.Root{root},
	})
	if err != nil || len(outcomes) != 1 {
		t.Fatalf("commit %s = %+v, %v, want one outcome", path, outcomes, err)
	}
	return outcomes[0]
}

func TestAppendLogEntry_CommitsOneOfTwoRemovalsAtTheSameVersion(t *testing.T) {
	o := newOwner(t)
	anna, bo := o.addReader(t, o.newReader(t), "Anna"), o.addReader(t, o.newReader(t), "Bo")
	root := o.readRoot(t)

	first := o.appendRemoval(t, root, anna.Fingerprint)
	second := o.appendRemoval(t, root, bo.Fingerprint)

	if !first || second {
		t.Errorf("committed = %v and %v, want the first removal only", first, second)
	}
	head := o.readRoot(t)
	if _, isReader := head.FindReaderByFingerprint(anna.Fingerprint); isReader || head.CountActiveReaders() != 1 || head.Version != root.Version+1 || head.Epoch != root.Epoch+1 {
		t.Errorf("share = version %d, epoch %d, readers %+v, want the removal of Anna at version %d", head.Version, head.Epoch, head.Readers, root.Version+1)
	}
}

func TestCommitRevisions_ReportsAStaleEpochForANoteOfTheEpochBeforeARemoval(t *testing.T) {
	o := newOwner(t)
	anna := o.addReader(t, o.newReader(t), "Anna")
	before := o.readRoot(t)
	o.removeReader(t, anna.Fingerprint)

	refused := o.commitNote(t, before, "Food/Bread.md")
	committed := o.commitNote(t, o.readRoot(t), "Food/Bread.md")

	if refused.Status != transfer.StaleEpoch {
		t.Errorf("status at the epoch before the removal = %v, want StaleEpoch", refused.Status)
	}
	if committed.Status != transfer.Committed {
		t.Errorf("status at the epoch of the share = %v, want Committed", committed.Status)
	}
	heads := o.c.ReadChanges(t, o.vault.ID)
	if len(heads) != 1 || heads[0].GetRevision().GetEpoch() != 1 || len(heads[0].GetRevision().GetShareRootId()) != 16 {
		t.Errorf("heads = %v, want one share revision of epoch 1", heads)
	}
}

func TestCommitRevisions_ShowsTheServerNoPathAndNoTextOfASharedNote(t *testing.T) {
	o := newOwner(t)

	outcome := o.commitNote(t, o.readRoot(t), "Food/Bread.md")

	heads := o.c.ReadChanges(t, o.vault.ID)
	if outcome.Status != transfer.Committed || len(heads) != 1 || len(heads[0].GetRevision().GetShareRootId()) != 16 {
		t.Fatalf("outcome = %+v, heads = %v, want one share revision", outcome, heads)
	}
	for _, path := range []string{"Bread", folder} {
		if bytes.Contains(heads[0].GetRevision().GetEncMeta(), []byte(path)) {
			t.Errorf("the metadata of the share revision shows %q", path)
		}
	}
	if bytes.Contains(o.c.ReadStoredBlobs(t), []byte("flour")) {
		t.Error("the server has the text of the note")
	}
}
