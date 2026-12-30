package stacktest

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"sync/atomic"
	"testing"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	domainsession "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	serveradapter "github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog/cataloglog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
)

// DefaultPlan is the plan a session buys, the cheapest of the payment stand-in.
const DefaultPlan = "prod_basic"

// Signer is the identity of a device: it signs and seals for Numen Sync, and signs for another plugin such as Numen Account.
type Signer interface {
	ports.Identity
	ports.Crypto
	SignForPlugin(pluginID string, message []byte) ([]byte, error)
}

// Session is one device at the server of a test, with the adapters of the plugin that talk to the server. It has no vault and no files.
type Session struct {
	Clock    *Clock
	Server   *Server
	Identity Signer
	Cloud    *Cloud
	Roots    []ed25519.PublicKey
	Sessions *serveradapter.Server
	Network  *Link
	SignIns  *signin.Count

	token atomic.Value
}

// NewSession returns the session of the device before its first sign-in.
func NewSession(server *Server, clock *Clock, identity Signer) *Session {
	network := server.NewLink()
	s := &Session{
		Clock: clock, Server: server, Identity: identity, Cloud: nil, Roots: server.GetRoots(),
		Sessions: serveradapter.New(serveradapter.Config{Address: server.AccountURL, HTTP: &http.Client{Transport: network}, Now: clock.Now}),
		Network:  network, SignIns: signin.NewCount(), token: atomic.Value{},
	}
	s.token.Store("")
	s.Cloud = s.NewCloud(server.URL, s.SignIn)
	return s
}

// StartSession signs the device of a new account in to the real server and buys the plan.
func StartSession(t *testing.T, plan string) *Session {
	t.Helper()
	clock := NewClock(GetStart())
	server := NewServer(t, clock)
	s := NewSession(server, clock, NewDevice(t))
	if err := s.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.Subscribe(t, server.Stack, plan)
	return s
}

// GetToken returns the session token of the last sign-in, or an empty string before one.
func (s *Session) GetToken() string {
	token, ok := s.token.Load().(string)
	if !ok {
		return ""
	}
	return token
}

func (s *Session) SignIn(ctx context.Context) error {
	public, err := s.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	challenge, err := s.Sessions.GetChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return err
	}
	signature, err := s.Identity.SignAsDevice(ctx, challenge.Message)
	if err != nil {
		return err
	}
	opened, err := s.Sessions.SignIn(ctx, domainsession.Proof{
		ChallengeID: challenge.ID, DeviceSignKey: public.DeviceSignKey, Signature: signature, Chain: public.Chain, IsReopening: false,
	})
	if err != nil {
		return err
	}
	s.token.Store(opened.Token)
	s.SignIns.AddSignIn()
	return nil
}

func (s *Session) HasSession(t *testing.T) bool {
	t.Helper()
	_, isLive := s.Server.ReadSession(t, s.GetToken())
	return isLive
}

func (s *Session) NewHTTP() *http.Client { return &http.Client{Transport: s.Network} }

// NewCloud returns the cloud adapter of this device over the address, with the stream client that has no
// timeout, both over the network link of this device, and refresh as the way to sign in again.
func (s *Session) NewCloud(address string, refresh func(context.Context) error) *Cloud {
	return NewCloudFor(cloud.Config{
		Address: address, SignInAddress: s.Server.AccountURL, HTTP: s.NewHTTP(), Stream: s.NewHTTP(), Token: s.GetToken, Roots: s.Roots, Now: s.Clock.Now,
		Refresh: func(ctx context.Context, _ string) error { return refresh(ctx) }, Storage: nil, StorageTimeout: 0, Serials: nil,
		Clock: InstantClock{Clock: s.Clock}, Jitter: NewJitter(0),
	})
}

func (s *Session) GetDeviceSignKey(t *testing.T) []byte {
	t.Helper()
	public, err := s.Identity.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return public.DeviceSignKey
}

// CreateVault adds a synced vault to the account by the first entry of its catalog, and returns its id with a new key.
func (s *Session) CreateVault(t *testing.T) transfer.Vault {
	t.Helper()
	vault := transfer.Vault{ID: make([]byte, 16), Key: [32]byte{}, Later: nil}
	for _, random := range [][]byte{vault.ID, vault.Key[:]} {
		if _, err := rand.Read(random); err != nil {
			t.Fatal(err)
		}
	}
	answer, err := s.Cloud.AppendCatalogEntry(t.Context(), s.NewCatalogEntry(t, nil, vault.ID, true, []byte("sealed body")))
	if err != nil || !answer.GetCommitted() {
		t.Fatalf("create the vault: %v, %v", answer, err)
	}
	return vault
}

// NewState returns the stores of this device over the store folders of the host.
func (s *Session) NewState(host ports.Host) *State {
	return NewState(hoststore.New(host).WithServer(s.Server.URL))
}

// NewUploads returns what an upload and a commit work with, over the files and the store of the host the test gives.
func (s *Session) NewUploads(host ports.Host, state *State) groups.Uploads {
	return groups.Uploads{
		Uploader: s.Cloud, Encoder: blobseal.New(), Uploads: cloud.NewUploader(s.Cloud.BlobAPI, s.Clock.Now), Entries: state, Digests: digest.Sha256{},
		Revisions: cloud.NewRevisions(s.Cloud), RevisionFormat: cloud.RevisionFormat{}, Identity: s.Identity, Crypto: s.Identity, Metas: syncformat.New(),
		Host: host, Random: rand.Reader, Clock: s.Clock, Sent: state,
	}
}

// NewCatalogs returns what the use cases of the catalog work with, over the vaults and the store of the host the test gives. The chain of the device is the one the test
// gave it: the core adopts none.
func (s *Session) NewCatalogs(host ports.Host, state *State, health ports.Health) groups.Catalogs {
	remote := cloud.NewCatalog(s.Cloud, s.Cloud)
	return groups.Catalogs{
		Log: cataloglog.Deps{
			Catalog: remote, Format: cloud.CatalogFormat{}, Bodies: syncformat.NewCatalogBodies(), Chain: s.Cloud, Crypto: s.Identity, Identity: s.Identity,
			Journals: state, Core: nil,
		},
		Host: host, Links: state, Cloud: remote, Challenges: s.Sessions, Forget: state, Health: health, Random: rand.Reader, Locker: state, Vaults: nil, Errors: nil,
	}
}

// CommitNote commits a new note of the text to the vault, as a pass does after the note was written.
func (s *Session) CommitNote(t *testing.T, vault transfer.Vault, path, text string) ports.CommitOutcome {
	t.Helper()
	host := storetest.NewHost("Test")
	in := ports.CommitInput{VaultID: "Test", Vault: vault, Files: []transfer.File{{
		FileID: nil, ParentRev: nil, ParentVersion: 0, Path: path, Content: []byte(text), ModifiedAt: s.Clock.Now().UnixNano(), Stat: nil,
	}}, Shares: nil}
	outcomes, err := commit.NewCommitRevisions(s.NewUploads(host, s.NewState(host)).NewCommitDeps()).Execute(t.Context(), in)
	if err != nil || len(outcomes) != 1 || outcomes[0].Status != transfer.Committed {
		t.Fatalf("commit %s = %+v, %v, want committed", path, outcomes, err)
	}
	return outcomes[0]
}

func (s *Session) ReadCatalog(t *testing.T) []*syncv1.CatalogEntry {
	t.Helper()
	entries, err := s.Cloud.GetCatalog(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func (s *Session) ReadChanges(t *testing.T, remoteID []byte) []*syncv1.StoredRevision {
	t.Helper()
	var all []*syncv1.StoredRevision
	var since uint64
	for {
		page, err := s.Cloud.GetChanges(t.Context(), remoteID, since, 0)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page.GetChanges()...)
		if !page.GetHasMore() {
			return all
		}
		since = page.GetNextSeq()
	}
}
