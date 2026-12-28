package endorse_test

import (
	"crypto/rand"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/listheads"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share/readshares"
)

const connected = "Test"

// member is a device of an account at the real server, with one vault that has no files.
type member struct {
	c        *stacktest.Session
	device   *stacktest.Device
	state    *stacktest.State
	catalogs groups.Catalogs
	keys     groups.Keys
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
	state := c.NewState(host)
	catalogs := c.NewCatalogs(host, state, health.NewClient(endpoint))
	log := catalogs.Log
	return &member{c: c, device: device, state: state, catalogs: catalogs, keys: groups.Keys{
		Catalog: log.Catalog, CatalogFormat: log.Format, Bodies: log.Bodies, Chain: log.Chain, Crypto: device, Identity: device, Host: host, Links: state, Random: rand.Reader,
		Revisions: cloud.NewRevisions(c.Cloud), RevisionFormat: cloud.RevisionFormat{}, Metas: syncformat.New(),
		Shares: cloud.NewShares(c.Cloud, c.Cloud), ShareFormat: cloud.ShareFormat{}, Core: nil,
	}}
}

func (m *member) connectNew(t *testing.T) string {
	t.Helper()
	if err := catalog.NewConnectVault(m.catalogs.NewCatalogDeps()).Execute(t.Context(), catalog.ConnectInput{VaultID: connected, Mode: catalog.ModeNew, RemoteID: ""}); err != nil {
		t.Fatal(err)
	}
	link, err := m.state.ReadLink(t.Context(), connected)
	if err != nil {
		t.Fatal(err)
	}
	return link.RemoteVaultID
}

func (m *member) readVault(t *testing.T, remoteID string) transfer.Vault {
	t.Helper()
	id, err := hex.DecodeString(remoteID)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := catalog.NewListVaultKeys(m.catalogs.NewCatalogDeps()).Execute(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return transfer.Vault{ID: id, Key: [32]byte(keys[0].Key), Later: nil}
}

func (m *member) newEndorse() *endorse.Endorse {
	shares := readshares.NewReadShares(readshares.Deps{
		Shares: m.keys.Shares, OwnedShares: m.state, ShareFormat: m.keys.ShareFormat, Crypto: m.device, Identity: m.device, Links: m.state,
		States: m.state, Positions: syncformat.New(), Codec: syncformat.New(), Random: rand.Reader,
	})
	return endorse.NewEndorse(m.keys.NewEndorseDeps(shares))
}

func (m *member) listHeads(t *testing.T, remoteID string) []ports.Head {
	t.Helper()
	heads, err := listheads.NewListHeads(listheads.Deps{
		Keys: catalog.NewListVaultKeys(m.catalogs.NewCatalogDeps()), Heads: m.keys.NewListVaultHeads(),
	}).Execute(t.Context(), remoteID)
	if err != nil {
		t.Fatal(err)
	}
	return heads
}

func TestEndorse_ADeviceThatJoinsAfterTheRevokeReadsTheEndorsedNoteOfTheRevokedPhoneAndNoLaterOne(t *testing.T) {
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	laptopDevice := stacktest.NewDevice(t)
	phoneDevice := laptopDevice.AddDevice(t)
	laptop, phone := newMember(t, server, clock, laptopDevice), newMember(t, server, clock, phoneDevice)
	laptop.c.Subscribe(t, server.Stack, stacktest.DefaultPlan)
	remoteID := laptop.connectNew(t)
	vault := phone.readVault(t, remoteID)
	phone.c.CommitNote(t, vault, "Shopping list.md", "milk")
	laptop.c.CommitNote(t, vault, "Plan.md", "tea")

	if err := laptop.newEndorse().Execute(t.Context(), [][]byte{phone.c.GetDeviceSignKey(t)}); err != nil {
		t.Fatal(err)
	}
	phone.c.CommitNote(t, vault, "Ideas.md", "walk")
	revoke := laptopDevice.RevokeDevice(t, phoneDevice)
	if _, err := laptop.c.AppendChain(t.Context(), revoke.Bytes()); err != nil {
		t.Fatal(err)
	}
	laptopDevice.AdoptChain(t, revoke)
	late := newMember(t, server, clock, laptopDevice.AddDevice(t))

	want := []ports.Head{{Path: "Plan.md", Hash: note.Hash([]byte("tea"))}, {Path: "Shopping list.md", Hash: note.Hash([]byte("milk"))}}
	if heads := late.listHeads(t, remoteID); !slices.Equal(heads, want) {
		t.Errorf("heads = %+v, want %+v: the note of the laptop and the endorsed one of the phone", heads, want)
	}
}
