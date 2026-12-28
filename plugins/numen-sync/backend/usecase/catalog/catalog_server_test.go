package catalog_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog/cataloglog"
)

const connected domain.VaultID = "Test"

// member is a device of an account at the real server, with one vault that has no files.
type member struct {
	c      *stacktest.Session
	device *stacktest.Device
	host   *storetest.Host
	state  *stacktest.State
	deps   catalog.Deps
}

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
	host := storetest.NewHost(connected)
	state, remote := c.NewState(host), cloud.NewCatalog(c.Cloud, c.Cloud)
	return &member{c: c, device: device, host: host, state: state, deps: groups.Catalogs{
		Log: cataloglog.Deps{
			Catalog: remote, Format: cloud.CatalogFormat{}, Bodies: syncformat.NewCatalogBodies(), Chain: c.Cloud, Crypto: device, Identity: device, Journals: state, Core: nil,
		},
		Host: host, Links: state, Cloud: remote, Challenges: c.Sessions, Forget: state, Health: health.NewClient(endpoint), Random: rand.Reader, Locker: state,
	}.NewCatalogDeps()}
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
	if err := catalog.NewConnectVault(m.deps).Execute(t.Context(), catalog.ConnectInput{VaultID: connected, Mode: mode, RemoteID: remoteID}); err != nil {
		t.Fatal(err)
	}
}

func (m *member) readRemoteID(t *testing.T) string {
	t.Helper()
	link, err := m.state.ReadLink(t.Context(), connected)
	if err != nil {
		t.Fatal(err)
	}
	return link.RemoteVaultID
}

func (m *member) listRemote(t *testing.T) []vaultlink.RemoteVault {
	t.Helper()
	vaults, err := catalog.NewListRemoteVaults(m.deps).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return vaults
}

// commitNote commits a note to the connected vault under a key of the test, as the server reads no key.
func (m *member) commitNote(t *testing.T) {
	t.Helper()
	id, err := hex.DecodeString(m.readRemoteID(t))
	if err != nil {
		t.Fatal(err)
	}
	m.c.CommitNote(t, transfer.Vault{ID: id, Key: [32]byte{1}, Later: nil}, "Food/Soup.md", "carrots")
}

type noShares struct{}

func (noShares) Execute(context.Context, domain.VaultID) error { return nil }

func TestConnectVault_AppendsTheCreatingEntryWithTheNameAndTheKeySealed(t *testing.T) {
	m := newSubscribedMember(t)

	m.connect(t, catalog.ModeNew, "")

	entries := m.c.ReadCatalog(t)
	if len(entries) != 1 {
		t.Fatalf("catalog has %d entries, want 1", len(entries))
	}
	entry := entries[0]
	if entry.GetVersion() != 1 || len(entry.GetPrevHash()) != 0 || !entry.GetCreatesVault() || len(entry.GetVaultId()) != 16 {
		t.Errorf("entry = version %d, prev %x, creates %v, vault %x; want version 1, no prev, creating, 16 bytes",
			entry.GetVersion(), entry.GetPrevHash(), entry.GetCreatesVault(), entry.GetVaultId())
	}
	if !bytes.Equal(entry.GetAuthorDeviceSignKey(), m.c.GetDeviceSignKey(t)) {
		t.Error("the author of the entry is not this device")
	}
	if !identity.VerifyForPlugin(entry.GetAuthorDeviceSignKey(), accountprotocol.SignInPluginID, syncprotocol.GetCatalogEntryMessage(entry), [64]byte(entry.GetSignature())) {
		t.Error("the signature of the entry does not verify under the plugin id")
	}
	opened, err := m.device.OpenData(t.Context(), vaultlink.GetCatalogContext(entry.GetVaultId(), entry.GetVersion()), entry.GetEncBody())
	if err != nil {
		t.Fatal(err)
	}
	body, err := syncformat.NewCatalogBodies().ParseCatalogBody(opened)
	if err != nil || body.Name != "Test" || body.LocalID != "Test" || len(body.Key) != 32 {
		t.Fatalf("body = %+v, error = %v, want the name and the local id Test and a key of 32 bytes", body, err)
	}
	if bytes.Contains(entry.GetEncBody(), []byte("Test")) || bytes.Contains(entry.GetEncBody(), body.Key) {
		t.Error("the body on the server shows the name or the key as plain bytes")
	}
}

func TestListRemoteVaults_ListsTheBytesTheServerStoresOfAVault(t *testing.T) {
	m := newSubscribedMember(t)
	m.connect(t, catalog.ModeNew, "")
	m.commitNote(t)

	if listed := m.listRemote(t); len(listed) != 1 || listed[0].SizeBytes == 0 {
		t.Errorf("remote vaults = %+v, want one vault with the bytes of the note", listed)
	}
}

func TestDeleteCloudVault_DeletesTheVaultAndItsBytesOnTheServer(t *testing.T) {
	m := newSubscribedMember(t)
	m.connect(t, catalog.ModeNew, "")
	m.commitNote(t)

	if err := catalog.NewDeleteCloudVault(m.deps, noShares{}).Execute(t.Context(), m.readRemoteID(t)); err != nil {
		t.Fatal(err)
	}

	if listed := m.listRemote(t); len(listed) != 0 {
		t.Errorf("remote vaults = %+v, want none", listed)
	}
	if usage, err := m.c.Cloud.GetVaultUsage(t.Context()); err != nil || len(usage) != 0 {
		t.Errorf("server usage = %v, %v, want none", usage, err)
	}
}

// newMemberAfterRevoke returns the device that stays after the device that made the vault was revoked with the head of the catalog as its boundary.
func newMemberAfterRevoke(t *testing.T) *member {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	laptop := stacktest.NewDevice(t)
	phone := laptop.AddDevice(t)
	first, second := newMember(t, server, clock, laptop), newMember(t, server, clock, phone)
	first.c.Subscribe(t, server.Stack, stacktest.DefaultPlan)
	first.connect(t, catalog.ModeNew, "")
	second.connect(t, catalog.ModeExisting, first.readRemoteID(t))
	entries := second.c.ReadCatalog(t)
	head := entries[len(entries)-1]
	boundary := identity.LogPosition{Log: syncprotocol.GetCatalogLogID(), Version: head.GetVersion(), Hash: syncprotocol.GetCatalogEntryID(head)}
	phone.AdoptChain(t, phone.RevokeDevice(t, laptop, boundary))
	return second
}

func TestListRemoteVaults_ListsTheVaultOfADeviceRevokedWithTheCatalogBoundary(t *testing.T) {
	m := newMemberAfterRevoke(t)

	if vaults := m.listRemote(t); len(vaults) != 1 || vaults[0].Name != "Test" || !vaults[0].IsConnected {
		t.Errorf("remote vaults = %+v, want the vault Test that the revoked device made, connected", vaults)
	}
}

func TestRenameRemoteVault_RenamesAVaultOfADeviceRevokedWithTheCatalogBoundary(t *testing.T) {
	m := newMemberAfterRevoke(t)
	m.host.Vaults[0].Name = "Work"

	renamed, err := catalog.NewRenameRemoteVault(m.deps).Execute(t.Context(), connected)

	if err != nil || !renamed {
		t.Fatalf("renamed = %v, error = %v, want the rename appended", renamed, err)
	}
	if vaults := m.listRemote(t); len(vaults) != 1 || vaults[0].Name != "Work" {
		t.Errorf("remote vaults = %+v, want the vault named Work", vaults)
	}
}
