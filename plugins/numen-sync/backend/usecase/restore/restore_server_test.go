package restore_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	usecase "github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/restore"
)

const source domain.VaultID = "Test"

// member is a device of an account at a server of its own, with one vault that has no files.
type member struct {
	c        *stacktest.Session
	state    *stacktest.State
	catalogs catalog.Deps
	recovery groups.Recovery
}

// emptyVault is a host whose vault has no file to read.
type emptyVault struct{ *storetest.Host }

func (emptyVault) GetFiles(domain.VaultID) ports.Files { return nil }

func newMember(t *testing.T, server *stacktest.Server, clock *stacktest.Clock, device *stacktest.Device) *member {
	t.Helper()
	c := stacktest.NewSession(server, clock, device)
	if err := c.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	endpoint, err := hostcall.ReadVars(healthtest.NewHost(t).BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	host := emptyVault{Host: storetest.NewHost(source)}
	state := c.NewState(host)
	return &member{c: c, state: state, catalogs: c.NewCatalogs(host, state, health.NewClient(endpoint)).NewCatalogDeps(), recovery: groups.Recovery{
		Epochs: c.Cloud, Mirror: state, Catalog: cloud.NewCatalog(c.Cloud, c.Cloud), CatalogFormat: cloud.CatalogFormat{}, BlobLocations: cloud.NewBlobs(c.Cloud.BlobAPI),
		Unrestored: state, Chain: c.Cloud, Identity: device, Revisions: cloud.NewRevisions(c.Cloud), RevisionFormat: cloud.RevisionFormat{}, Metas: syncformat.New(), Crypto: device,
		Host: host, State: state, Clock: clock,
	}}
}

func newSubscribedMember(t *testing.T) *member {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	m := newMember(t, server, clock, stacktest.NewDevice(t))
	m.c.Subscribe(t, server.Stack, stacktest.DefaultPlan)
	return m
}

func (m *member) connect(t *testing.T, mode catalog.Mode, remoteID string) {
	t.Helper()
	if err := catalog.NewConnectVault(m.catalogs).Execute(t.Context(), catalog.ConnectInput{VaultID: source, Mode: mode, RemoteID: remoteID}); err != nil {
		t.Fatal(err)
	}
}

func (m *member) readLink(t *testing.T) vaultlink.Link {
	t.Helper()
	link, err := m.state.ReadLink(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

type noShares struct{}

func (noShares) Execute(context.Context, domain.VaultID) ([]share.Root, error) { return nil, nil }

func (m *member) readCache(t *testing.T) []*syncv1.CatalogEntry {
	t.Helper()
	journal, err := m.state.ReadJournal(t.Context(), restore.KindCatalog)
	if err != nil {
		t.Fatal(err)
	}
	var entries []*syncv1.CatalogEntry
	for _, raw := range journal.Entries {
		entry, decodeErr := syncprotocol.DecodeCatalogEntry(raw)
		if decodeErr != nil {
			t.Fatal(decodeErr)
		}
		entries = append(entries, entry)
	}
	return entries
}

func isSameEntry(t *testing.T, a, b *syncv1.CatalogEntry) bool {
	t.Helper()
	left, err := syncprotocol.EncodeCatalogEntry(a)
	if err != nil {
		t.Fatal(err)
	}
	right, err := syncprotocol.EncodeCatalogEntry(b)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(left, right)
}

func restoreAndAnnounce(t *testing.T, own *ownstacktest.Stack, kept ownstacktest.Snapshot) {
	t.Helper()
	own.RollBack(t, kept)
	own.CreateRestoreEpoch(t)
}

func TestRecoverAccount_SendsTheCachedCatalogEntriesTheServerLost(t *testing.T) {
	own := ownstacktest.Get(t)
	m := newSubscribedMember(t)
	kept := own.CreateSnapshot(t)
	m.connect(t, catalog.ModeNew, "")
	restoreAndAnnounce(t, own, kept)

	err := m.recovery.NewRecoverAccount().Execute(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	cached, server := m.readCache(t), m.c.ReadCatalog(t)
	if len(server) != 1 || len(cached) != 1 || !isSameEntry(t, cached[0], server[0]) {
		t.Errorf("server holds %d entries, want the one entry of the cache again", len(server))
	}
}

func TestRecoverVault_StoresTheEpochIdOfTheSignedAnnouncement(t *testing.T) {
	own := ownstacktest.Get(t)
	m := newSubscribedMember(t)
	m.connect(t, catalog.ModeNew, "")
	announced := own.CreateRestoreEpoch(t)

	if err := usecase.NewRecoverVault(m.recovery.NewVaultDeps(nil, nil, noShares{})).Execute(t.Context(), source); err != nil {
		t.Fatal(err)
	}

	if got := m.readLink(t).RestoreEpochID; !bytes.Equal(got, announced) {
		t.Errorf("epoch id of the link = %x, want %x of the announcement", got, announced)
	}
}

func TestRecoverAccount_SendsTheCachedEntryOfADeviceRevokedWithTheCatalogBoundary(t *testing.T) {
	own := ownstacktest.Get(t)
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	laptop := stacktest.NewDevice(t)
	desktop := laptop.AddDevice(t)
	first, second := newMember(t, server, clock, laptop), newMember(t, server, clock, desktop)
	first.c.Subscribe(t, server.Stack, stacktest.DefaultPlan)
	kept := own.CreateSnapshot(t)
	first.connect(t, catalog.ModeNew, "")
	second.connect(t, catalog.ModeExisting, first.readLink(t).RemoteVaultID)
	cached := second.readCache(t)
	if len(cached) != 1 {
		t.Fatalf("the cache of the desktop holds %d entries, want the entry of the laptop", len(cached))
	}
	revoked := desktop.RevokeDevice(t, laptop, identity.LogPosition{
		Log: syncprotocol.GetCatalogLogID(), Version: cached[0].GetVersion(), Hash: syncprotocol.GetCatalogEntryID(cached[0]),
	})
	if _, err := second.c.AppendChain(t.Context(), revoked.Bytes()); err != nil {
		t.Fatal(err)
	}
	desktop.AdoptChain(t, revoked)
	restoreAndAnnounce(t, own, kept)

	err := second.recovery.NewRecoverAccount().Execute(t.Context())

	if err != nil {
		t.Fatalf("Execute = %v, want the cache that reaches the boundary of the revoke kept and sent", err)
	}
	after := second.c.ReadCatalog(t)
	if got := second.readCache(t); len(got) != 1 || len(after) != 1 || !isSameEntry(t, got[0], after[0]) {
		t.Errorf("cache holds %d entries, server %d, want the entry of the laptop in both", len(got), len(after))
	}
	vaults, err := catalog.NewListRemoteVaults(second.catalogs).Execute(t.Context())
	if err != nil || len(vaults) != 1 || vaults[0].Name != string(source) {
		t.Errorf("remote vaults = %+v, error = %v, want the vault the laptop made", vaults, err)
	}
}
