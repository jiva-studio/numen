package rotatevaultkeys_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/boundarytest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/rotatevaultkeys"
)

const vault = "Test"

func TestExecute_RotatesTheKeyOfAVaultThatAComputerRevokedWithTheCatalogBoundaryMade(t *testing.T) {
	t.Parallel()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	first := synctest.NewFirstComputer(t, server, clock, vault, words)
	first.Connect(t, vault)
	second := synctest.NewLinkedComputer(t, server, clock, "Copy", words)
	second.ConnectExisting(t, "Copy", first.Link(t, vault).RemoteVaultID)
	before := len(second.ReadCatalog(t))
	boundarytest.RevokeWithBoundaries(t, words, first, []identity.LogPosition{boundarytest.GetCatalogBoundary(t, second)}, second)

	rotated, err := rotatevaultkeys.NewRotateVaultKeys(second.RotateDeps()).Execute(t.Context())

	if err != nil || rotated != 1 {
		t.Fatalf("rotated = %d, error = %v, want the vault rotated to the epoch of the revoke", rotated, err)
	}
	entries := second.ReadCatalog(t)
	if len(entries) != before+1 {
		t.Fatalf("catalog has %d entries, want %d", len(entries), before+1)
	}
	if keys := second.OpenCatalogBody(t, entries[len(entries)-1]).Keys; len(keys) != 2 || keys[1].Epoch != 1 {
		t.Errorf("keys of the new entry = %+v, want the keys of epochs 0 and 1", keys)
	}
}
