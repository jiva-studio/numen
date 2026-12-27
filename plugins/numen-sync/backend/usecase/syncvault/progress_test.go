package syncvault_test

import (
	"crypto/rand"
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/syncphase"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/listvaults"
)

func TestSyncVault_TheListOfVaultsCountsEveryFileAPassSendsFromItsStart(t *testing.T) {
	p := newPair(t)
	plan := "the plan for the week"
	video := make([]byte, 65<<20)
	if _, err := rand.Read(video); err != nil {
		t.Fatal(err)
	}
	p.a.WriteNote(source, "Notes/Plan.md", plan)
	p.a.WriteNote(source, "Videos/Trip.bin", string(video))
	p.a.Clock.Advance(time.Minute)
	list := listvaults.NewListVaults(p.a.SyncDeps().VaultList.NewListing())
	var progress transfer.Progress
	var listErr error
	p.server.RunAfterNext(syncv1connect.BlobServiceGetPartUrlsProcedure, func() {
		progress, listErr = readProgress(t, list)
	})

	sync(t, p.a, source)

	if listErr != nil {
		t.Fatal(listErr)
	}
	if want := uint64(len(plan) + len(video)); progress.TotalBytes != want || progress.SyncedBytes >= 1<<20 {
		t.Errorf("before the parts of the video went, the list showed %d of %d bytes, want none of the video sent of %d", progress.SyncedBytes, progress.TotalBytes, want)
	}
}

func readProgress(t *testing.T, list *listvaults.ListVaults) (transfer.Progress, error) {
	t.Helper()
	listing, err := list.Execute(t.Context(), syncphase.Device{IsChosen: true, IsReachable: true})
	if err != nil {
		return transfer.Progress{}, err
	}
	for _, vault := range listing.Vaults {
		if vault.ID == source {
			return vault.Progress, nil
		}
	}
	return transfer.Progress{}, fmt.Errorf("the list holds no vault %s", source)
}

func TestSyncVault_SendsTheFilesOfABatchSeveralAtOnce(t *testing.T) {
	p := newPair(t)
	for i := range 10 {
		p.a.WriteNote(source, fmt.Sprintf("Notes/N%d.md", i), fmt.Sprintf("text %d", i))
	}
	p.a.Clock.Advance(time.Minute)
	p.a.GetWrites().GatherUploads(8)

	sync(t, p.a, source)

	if got := p.a.GetWrites().GetMostUploadsAtOnce(); got < 2 || got > 8 {
		t.Errorf("the bucket received %d files at once, want from 2 to 8", got)
	}
}
