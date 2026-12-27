package synctest

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
)

// CommitRemoval commits the removal of the note over the revision the outcome names.
func (c *Computer) CommitRemoval(t *testing.T, vault transfer.Vault, notePath string, previous ports.CommitOutcome) {
	t.Helper()
	in := transfer.RemoveInput{Vault: vault, Records: []transfer.FileRecord{previous.Record}}
	outcomes, err := commit.NewCommitRemovals(c.CommitDeps()).Execute(t.Context(), in)
	if err != nil || len(outcomes) != 1 || outcomes[0].Status != transfer.Committed {
		t.Fatalf("the removal of %s = %+v, %v, want committed", notePath, outcomes, err)
	}
}

func (c *Computer) GetDeviceSignKey(t *testing.T) []byte {
	t.Helper()
	public, err := c.Account.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return public.DeviceSignKey
}
