package rotatevaultkeys_test

import (
	"crypto/rand"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/rotatevaultkeys"
)

func TestExecute_RotatesTheKeyOfAVaultThatADeviceRevokedWithTheCatalogBoundaryMade(t *testing.T) {
	t.Parallel()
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
	remoteID, _, _ := connect(t, first, catalog.ModeNew, "")
	_, host, state := connect(t, second, catalog.ModeExisting, remoteID)
	entries := second.ReadCatalog(t)
	head := entries[len(entries)-1]
	phone.AdoptChain(t, phone.RevokeDevice(t, laptop, identity.LogPosition{
		Log: syncprotocol.GetCatalogLogID(), Version: head.GetVersion(), Hash: syncprotocol.GetCatalogEntryID(head),
	}))
	log := second.NewCatalogs(host, state, nil).Log

	rotated, err := rotatevaultkeys.NewRotateVaultKeys(rotatevaultkeys.Deps{
		Catalog: log.Catalog, Format: log.Format, Bodies: log.Bodies, Chain: log.Chain, Crypto: phone, Identity: phone, Host: host, State: state, Random: rand.Reader, Core: nil,
	}).Execute(t.Context())

	if err != nil || rotated != 1 {
		t.Fatalf("rotated = %d, error = %v, want the vault rotated to the epoch of the revoke", rotated, err)
	}
	after := second.ReadCatalog(t)
	if len(after) != len(entries)+1 {
		t.Fatalf("catalog has %d entries, want %d", len(after), len(entries)+1)
	}
	last := after[len(after)-1]
	opened, err := phone.OpenData(t.Context(), vaultlink.GetCatalogContext(last.GetVaultId(), last.GetVersion()), last.GetEncBody())
	if err != nil {
		t.Fatal(err)
	}
	body, err := syncformat.NewCatalogBodies().ParseCatalogBody(opened)
	if err != nil || len(body.Keys) != 2 || body.Keys[1].Epoch != 1 {
		t.Errorf("body of the new entry = %+v, error = %v, want the keys of epochs 0 and 1", body, err)
	}
}

func connect(t *testing.T, c *stacktest.Session, mode catalog.Mode, remoteID string) (string, *storetest.Host, *stacktest.State) {
	t.Helper()
	endpoint, err := hostcall.ReadVars(healthtest.NewHost(t).BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	host := storetest.NewHost("Test")
	state := c.NewState(host)
	deps := c.NewCatalogs(host, state, health.NewClient(endpoint)).NewCatalogDeps()
	if err := catalog.NewConnectVault(deps).Execute(t.Context(), catalog.ConnectInput{VaultID: "Test", Mode: mode, RemoteID: remoteID}); err != nil {
		t.Fatal(err)
	}
	link, err := state.ReadLink(t.Context(), "Test")
	if err != nil {
		t.Fatal(err)
	}
	return link.RemoteVaultID, host, state
}
