package syncvault

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type freeLocker struct{ ports.VaultLocker }

func (freeLocker) LockPass(ctx context.Context, _ domain.VaultID) (context.Context, func(), error) {
	return ctx, func() {}, nil
}

type stubOpener struct{}

func (stubOpener) Execute(context.Context, domain.VaultID, vaultlink.Link) (ports.OpenedVault, bool, error) {
	return ports.OpenedVault{}, true, nil
}

func TestSyncVault_ListsTheChangesYoungerThanTheirDelayOnlyInAFlush(t *testing.T) {
	for _, one := range []struct {
		name             string
		run              func(*SyncVault, context.Context, domain.VaultID) error
		isSettlingListed bool
	}{
		{name: "flush", run: (*SyncVault).Flush, isSettlingListed: true},
		{name: "execute", run: (*SyncVault).Execute, isSettlingListed: false},
	} {
		t.Run(one.name, func(t *testing.T) {
			f := newPassFixture(t)
			f.use.deps.Locker, f.use.deps.Steps.Open = freeLocker{}, stubOpener{}

			if err := one.run(f.use, t.Context(), f.p.id); err != nil {
				t.Fatal(err)
			}

			if len(f.scan.Inputs) != 1 || f.scan.Inputs[0].IsSettlingListed != one.isSettlingListed {
				t.Errorf("scans = %+v, want one with IsSettlingListed %v", f.scan.Inputs, one.isSettlingListed)
			}
		})
	}
}
