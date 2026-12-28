package watchchanges_test

import (
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/watchchanges"
)

const target domain.VaultID = "Target"

func start(t *testing.T, deps watchchanges.Deps) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- watchchanges.NewWatchChanges(deps).Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute ended with %v, want context.Canceled", err)
		}
	})
}

func TestWatchChanges_ACommitOfAnotherDeviceWakesTheVaultOfThisDevice(t *testing.T) {
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	laptop := stacktest.NewDevice(t)
	phone := laptop.AddDevice(t)
	first, second := stacktest.NewSession(server, clock, laptop), stacktest.NewSession(server, clock, phone)
	for _, c := range []*stacktest.Session{first, second} {
		if err := c.SignIn(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	first.Subscribe(t, server.Stack, stacktest.DefaultPlan)
	vault := first.CreateVault(t)
	host := storetest.NewHost(target)
	state := second.NewState(host)
	if err := state.WriteLink(t.Context(), target, vaultlink.Link{RemoteVaultID: hex.EncodeToString(vault.ID)}); err != nil {
		t.Fatal(err)
	}
	wakes := &wakeLog{}
	start(t, watchchanges.Deps{
		Hints: second.Cloud, SignIns: second.SignIns, Host: host, Links: state, Waker: wakes, Snapshot: cloud.NewSnapshot(clock.Now), Chain: currentChain{}, Clock: clock,
		Jitter: stacktest.NewJitter(1),
	})
	stacktest.WaitUntil(t, "an open stream", func() bool { return server.CountStreams() == 1 })

	first.CommitNote(t, vault, "Shopping list.md", "milk")

	stacktest.WaitUntil(t, "the wake of the vault", func() bool { return wakes.Count(target) >= 1 })
}

type currentChain struct{}

func (currentChain) PutChainStale(context.Context, uint32) error { return nil }

type wakeLog struct {
	mu     sync.Mutex
	vaults []domain.VaultID
}

func (w *wakeLog) WakeAll() {}

func (w *wakeLog) WakeAllNow() {}

func (w *wakeLog) WakeForSeq(vault domain.VaultID, _ uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.vaults = append(w.vaults, vault)
}

func (w *wakeLog) Count(vault domain.VaultID) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(slices.DeleteFunc(slices.Clone(w.vaults), func(one domain.VaultID) bool { return one != vault }))
}
