package fetchfile_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
)

const (
	vaultID   domain.VaultID = "Test"
	guidePath string         = "Books/Guide.pdf"
)

// absentHost is a host whose vault lists one file that is not downloaded.
type absentHost struct {
	*storetest.Host
	absent *absentFile
}

func (h absentHost) GetAbsent(domain.VaultID) ports.Absent { return h.absent }

type absentFile struct {
	ports.Absent
	store  *storetest.Store
	listed host.AbsentFile
	filled []byte
}

func (a *absentFile) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) {
	return []host.AbsentFile{a.listed}, nil
}

func (a *absentFile) FillFile(_ context.Context, _, storeName string) error {
	a.filled = bytes.Clone(a.store.Files[storeName])
	return nil
}

func newLink(t *testing.T, c *stacktest.Session, vault transfer.Vault) vaultlink.Link {
	t.Helper()
	sealed, _, err := vaultlink.SealKeys(t.Context(), c.Identity, vault.ID, []vaultlink.VaultKey{{Epoch: 0, Key: vault.Key[:]}})
	if err != nil {
		t.Fatal(err)
	}
	return vaultlink.Link{RemoteVaultID: hex.EncodeToString(vault.ID), SealedKey: sealed}
}

func TestFetchFile_FillsTheAbsentFileWithTheBytesOfItsHeadOnTheServer(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	content := make([]byte, 5<<20)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	stored := storetest.NewHost(vaultID)
	absent := &absentFile{store: stored.Stores[vaultID], listed: host.AbsentFile{Path: guidePath, Size: int64(len(content)), Hash: note.Hash(content)}}
	device := absentHost{Host: stored, absent: absent}
	state, vault, blobs := c.NewState(device), c.CreateVault(t), cloud.NewBlobs(c.Cloud.BlobAPI)
	outcomes, err := commit.NewCommitRevisions(c.NewUploads(device, state).NewCommitDeps()).Execute(t.Context(), ports.CommitInput{
		VaultID: vaultID, Vault: vault, Files: []transfer.File{{Path: guidePath, Content: content}},
	})
	if err != nil || outcomes[0].Status != transfer.Committed {
		t.Fatalf("commit = %+v, %v, want committed", outcomes, err)
	}
	if err := state.WriteLink(t.Context(), vaultID, newLink(t, c, vault)); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteRecords(t.Context(), vaultID, []transfer.FileRecord{{FileID: outcomes[0].FileID, Path: guidePath, BaseHash: note.Hash(content)}}); err != nil {
		t.Fatal(err)
	}

	err = groups.Fetch{
		Stage: groups.Downloads{
			Blobs: blobs, Parts: blobs, Decoder: blobseal.New(), Entries: state, Records: state, Host: device, Digests: digest.Sha256{}, Clock: c.Clock, Progress: state,
		}.NewDownloads(),
		Revisions: cloud.NewRevisions(c.Cloud), Format: cloud.RevisionFormat{}, Openers: ports.Openers{Blobs: blobseal.New(), Metas: syncformat.New()},
		Blobs: blobs, Crypto: c.Identity, Host: device, State: state, Shares: nil, Identity: c.Identity, Chain: c.Cloud,
	}.NewFetchFile().Execute(t.Context(), vaultID, guidePath)

	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(absent.filled, content) {
		t.Errorf("the file was filled with %d bytes, want its %d bytes", len(absent.filled), len(content))
	}
}
