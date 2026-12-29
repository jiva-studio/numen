package syncdata_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/choicefile"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncdata"
)

type vaults struct {
	*pulltest.Host

	list []domain.Vault
}

func (v vaults) GetVaults(context.Context) ([]domain.Vault, error) { return v.list, nil }

type waker struct{ woken []domain.VaultID }

func (w *waker) PassVault(id domain.VaultID) { w.woken = append(w.woken, id) }

func newDeps(t *testing.T, data *pulltest.Data, ids ...domain.VaultID) (syncdata.Deps, *waker) {
	t.Helper()
	t.Setenv(cache.EnvDataDir, t.TempDir())
	var list []domain.Vault
	for _, id := range ids {
		list = append(list, domain.Vault{ID: id})
	}
	woken := &waker{woken: nil}
	return syncdata.Deps{
		Host: vaults{Host: &pulltest.Host{}, list: list}, Data: data, Switches: choicefile.New(cache.GetDataDir).GetSwitches(), Waker: woken,
	}, woken
}

func listStates(t *testing.T, deps syncdata.Deps) []bool {
	t.Helper()
	entries, err := syncdata.NewListEntries(deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
	var states []bool
	for _, one := range entries {
		states = append(states, one.IsOn)
	}
	return states
}

func TestExecute_ListsTheDeclaredEntriesOnUntilTurnedOff(t *testing.T) {
	data := &pulltest.Data{Entries: []host.VaultData{{ID: "history"}, {Owner: "sample.search", ID: "embeddings"}}}
	deps, woken := newDeps(t, data, "v1", "v2")

	if got := listStates(t, deps); !slices.Equal(got, []bool{true, true}) {
		t.Errorf("the entries were %v, want both on", got)
	}
	err := syncdata.NewSetEntry(deps).Execute(t.Context(), vaultlink.DataKey{Owner: "sample.search", ID: "embeddings"}, false)

	if err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
	if got := listStates(t, deps); !slices.Equal(got, []bool{true, false}) {
		t.Errorf("the entries were %v, want the second off", got)
	}
	if !slices.Equal(woken.woken, []domain.VaultID{"v1", "v2"}) {
		t.Errorf("woken %v, want every vault", woken.woken)
	}
}

func TestExecute_ListsNothingOnADeviceWithoutAVault(t *testing.T) {
	deps, _ := newDeps(t, &pulltest.Data{Entries: []host.VaultData{{ID: "history"}}})

	if got := listStates(t, deps); len(got) != 0 {
		t.Errorf("the entries were %v, want none", got)
	}
}

func TestExecute_WithDataThatCannotBeListed(t *testing.T) {
	refused := errors.New("the host failed")
	deps, _ := newDeps(t, &pulltest.Data{ListErr: refused}, "v1")

	if _, err := syncdata.NewListEntries(deps).Execute(t.Context()); !errors.Is(err, refused) {
		t.Errorf("Execute() err = %v, want %v", err, refused)
	}
}
