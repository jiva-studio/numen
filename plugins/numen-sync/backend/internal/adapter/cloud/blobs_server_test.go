package cloud_test

import (
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
)

func TestBlobs_LocateBlobsGetsAHundredAddressesInOneCall(t *testing.T) {
	c := stacktest.StartSession(t, stacktest.DefaultPlan)
	vault := c.CreateVault(t)
	host := storetest.NewHost("Test")
	files := make([]transfer.File, syncprotocol.MaxBlobURLs)
	for i := range files {
		files[i] = transfer.File{Path: fmt.Sprintf("Recipes/Recipe %03d.md", i), Content: []byte("salt")}
	}
	outcomes, err := commit.NewCommitRevisions(c.NewUploads(host, c.NewState(host)).NewCommitDeps()).Execute(t.Context(), ports.CommitInput{Vault: vault, Files: files})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([][]byte, len(outcomes))
	for i, one := range outcomes {
		ids[i] = one.Record.BlobID
	}
	blobs := cloud.NewBlobs(c.Cloud.BlobAPI)

	blobs.LocateBlobs(t.Context(), vault.ID, ids)

	for _, one := range []ports.CommitOutcome{outcomes[0], outcomes[len(outcomes)-1]} {
		id, size := one.Record.BlobID, checkedint.ClampUint64ToInt64(one.Record.BlobSize)
		if body, err := blobs.GetBlobPart(t.Context(), vault.ID, id, 0, size); err != nil || int64(len(body)) != size {
			t.Errorf("GetBlobPart(%x) = %d bytes, %v, want the %d bytes of the body", id, len(body), err, size)
		}
	}
	if got := c.Server.CountCalls(syncv1connect.BlobServiceGetBlobUrlsProcedure); got != 1 {
		t.Errorf("address requests = %d for %d blobs, want 1", got, len(ids))
	}
}
