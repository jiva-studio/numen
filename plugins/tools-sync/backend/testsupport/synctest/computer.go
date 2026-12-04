package synctest

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/recovery"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/remote"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/sharing"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/transfers"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	domainsession "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	accountadapter "github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/folders"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	serveradapter "github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/vaultnames"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/writegate"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/download"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/join"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/linkcourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listheads"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/localchanges"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/resolveconflict"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share/readshares"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/round"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/upload"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/errorwire"
)

// Host is the host of a computer for the plugin: the vaults of the installation and the files and the store
// folder of each, served by the vaults of the SDK test host.
type Host struct {
	Root  *hosttest.Vault
	Names *vaultnames.Edge
}

func (h Host) GetVaults(ctx context.Context) ([]domain.Vault, error) { return h.Root.GetVaults(ctx) }

func (h Host) GetFiles(id domain.VaultID) ports.Files {
	if h.Names == nil {
		return h.Root.With(id)
	}
	return h.Names.GetFiles(id, h.Root.With(id))
}

func (h Host) GetNotes(id domain.VaultID) ports.Notes {
	if h.Names == nil {
		return h.Root.With(id)
	}
	return h.Names.GetNotes(id, h.Root.With(id), h.Root.With(id))
}

func (h Host) GetAbsent(id domain.VaultID) ports.Absent {
	if h.Names == nil {
		return h.Root.With(id)
	}
	return h.Names.GetAbsent(id, h.Root.With(id), h.Root.With(id))
}

func (h Host) Store(id domain.VaultID) ports.Store { return h.Root.Store().With(id) }

func (h Host) GetTransfers(id domain.VaultID) ports.Transfers {
	if h.Names == nil {
		return h.Root.With(id)
	}
	return h.Names.GetTransfers(id, h.Root.With(id), h.Root.With(id))
}

// Computer is one computer of the person: an identity held by a host, a health host, vaults, a clock and the
// adapters of the plugin over them, signed in to the server.
type Computer struct {
	Clock     *Clock
	Server    *Server
	Fake      *accounttest.Fake
	Client    *account.Client
	Health    *healthtest.Host
	Vaults    *hosttest.Vault
	Host      ports.Host
	Notes     ports.NoteHost
	Cloud     *Cloud
	Roots     []ed25519.PublicKey
	Account   *accountadapter.Account
	Sessions  *serveradapter.Server
	State     *State
	Folders   *folders.ReceivedFolders
	LazyHeavy bool

	subscriptions  ports.Subscriptions
	network        *link
	healthEndpoint hostcall.Endpoint
	token          atomic.Value
	signedIn       atomic.Pointer[chan struct{}]
	downloadsOnce  sync.Once
	downloads      *download.DownloadFile
	retries        *transfer.Retries
}

func NewWords(t *testing.T) []string {
	t.Helper()
	return NewWordsFor(t, NewLabel(t))
}

// DefaultPlan is the plan a first computer buys, the cheapest of the payment stand-in.
const DefaultPlan = "prod_basic"

// NewFirstComputer makes a computer whose identity is the one the words recover, with a vault of the name, signs it in and
// buys the default plan: the account does not exist on the server before this call.
func NewFirstComputer(t *testing.T, server *Server, clock *Clock, vault string, words []string) *Computer {
	t.Helper()
	return NewFirstComputerOnPlan(t, server, clock, vault, words, DefaultPlan)
}

func NewFirstComputerOnPlan(t *testing.T, server *Server, clock *Clock, vault string, words []string, plan string) *Computer {
	t.Helper()
	c := NewUnsubscribedComputer(t, server, clock, vault, words)
	c.Subscribe(t, server.Stack, plan)
	return c
}

func NewUnsubscribedComputer(t *testing.T, server *Server, clock *Clock, vault string, words []string) *Computer {
	t.Helper()
	c := NewComputer(t, server, clock, hosttest.New(vault))
	c.Fake.StartRestore(words)
	if err := c.Client.CompleteRestore(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if err := c.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	return c
}

// NewSecondComputer makes a computer that restores the identity of the words, joining the account the first
// computer made on the server, with a vault of the name, and signs it in.
func NewSecondComputer(t *testing.T, server *Server, clock *Clock, vault string, words []string) *Computer {
	t.Helper()
	c := NewComputer(t, server, clock, hosttest.New(vault))
	c.Fake.StartRestore(words)
	if _, err := join.NewJoin(c.JoinDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := c.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	return c
}

// NewRestoredComputer makes a computer that restores the identity of the words as the core does: the other devices of the account stay and
// the keys move to a new epoch. It joins the account on the server, has a vault of the name, and signs in.
func NewRestoredComputer(t *testing.T, server *Server, clock *Clock, vault string, words []string) *Computer {
	t.Helper()
	c := NewComputer(t, server, clock, hosttest.New(vault))
	c.Fake.StartRestoreAsCore(words)
	if _, err := join.NewJoin(c.JoinDeps()).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := c.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	return c
}

// NewComputer makes a computer over the vault the test made, in memory or on disk, that holds no identity.
func NewComputer(t *testing.T, server *Server, clock *Clock, root *hosttest.Vault) *Computer {
	t.Helper()
	fake := accounttest.NewFake(t, syncprotocol.SignInPluginID)
	fake.SetClock(clock)
	healthHost := healthtest.NewHost(t)
	accountEndpoint, err := hostcall.ReadVars(fake.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	healthEndpoint, err := hostcall.ReadVars(healthHost.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	client := account.NewClient(accountEndpoint)
	host := Host{Root: root, Names: vaultnames.New()}
	network := &link{isOffline: atomic.Bool{}, origin: server.origin, dial: server.dial, server: server, writes: writegate.New()}
	web := &http.Client{Transport: network}
	receivedRoot := t.TempDir()
	c := &Computer{
		Clock: clock, Server: server, Fake: fake, Client: client, Health: healthHost, Vaults: root, Host: host, Notes: host,
		Cloud: nil, Roots: server.getRoots(), State: nil,
		LazyHeavy: false, Folders: folders.NewReceivedFolders(func() string { return receivedRoot }), token: atomic.Value{}, signedIn: atomic.Pointer[chan struct{}]{},
		network: network, downloadsOnce: sync.Once{}, downloads: nil, retries: transfer.NewRetries(), subscriptions: nil,
		Account:        accountadapter.New(client),
		Sessions:       serveradapter.New(serveradapter.Config{Address: server.URL, HTTP: web, Now: clock.Now}),
		healthEndpoint: healthEndpoint,
	}
	c.State = NewState(hoststore.New(c.Host).WithServer(server.URL))
	c.token.Store("")
	c.signedIn.Store(new(make(chan struct{})))
	c.Cloud = c.NewCloud(server.URL, c.SignIn)
	return c
}

func (c *Computer) getToken() string {
	token, ok := c.token.Load().(string)
	if !ok {
		return ""
	}
	return token
}

func (c *Computer) SignIn(ctx context.Context) error {
	public, err := c.Account.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	challenge, err := c.Sessions.GetChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return err
	}
	signature, err := c.Account.SignAsDevice(ctx, challenge.Message)
	if err != nil {
		return err
	}
	opened, err := c.Sessions.SignIn(ctx, domainsession.Proof{
		ChallengeID: challenge.ID, DeviceSignKey: public.DeviceSignKey, Signature: signature, Chain: public.Chain,
	})
	if err != nil {
		return err
	}
	c.token.Store(opened.Token)
	close(*c.signedIn.Swap(new(make(chan struct{}))))
	return nil
}

func (c *Computer) WatchSignIn() <-chan struct{} {
	return *c.signedIn.Load()
}

func (c *Computer) AddVault(t *testing.T, name string) {
	t.Helper()
	if _, err := c.Vaults.AddVault(t.Context(), "/vaults/"+name, name); err != nil {
		t.Fatal(err)
	}
}

func (c *Computer) NewHTTP() *http.Client { return &http.Client{Transport: c.network} }

func (c *Computer) NewHealth() *health.Client { return health.NewClient(c.healthEndpoint) }

func (c *Computer) CatalogDeps() catalog.Deps {
	catalogSide := cloud.NewCatalog(c.Cloud, c.Cloud)
	return catalog.Deps{
		Catalog: catalogSide, Format: cloud.CatalogFormat{}, Chain: c.Cloud, Crypto: c.Account, Identity: c.Account, Host: c.Host, State: c.State, Journals: c.State,
		Cloud: catalogSide, Challenges: c.Sessions, Forget: c.State, Health: c.NewHealth(), Random: rand.Reader, Locker: c.State,
	}
}

func (c *Computer) LocalChangesDeps() localchanges.Deps {
	return localchanges.Deps{Host: c.Host, State: c.State, Clock: c.Clock}
}

func (c *Computer) WireDeps() assembly.PassDeps {
	wired := assembly.PassDeps{
		Transfers: transfers.Deps{
			BlobUploader: c.Cloud, BlobEncoder: blobseal.Cipher{}, Uploads: cloud.NewUploader(c.Cloud.BlobAPI, c.Clock.Now), UploadEntries: c.State,
			DownloadBlobs: cloud.NewBlobs(c.Cloud.BlobAPI), DownloadEntries: c.State, Digests: digest.Sha256{}, LazyHeavy: c.LazyHeavy, Downloads: nil, Retries: c.retries,
		},
		Pauses: c.State, Pending: c.State, Approvals: c.State, Absences: c.State, RemovalDelay: func() time.Duration { return RemovalDelay },
		Conflicts: resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: c.Host}),
	}
	c.downloadsOnce.Do(func() { c.downloads = assembly.NewDownloads(c.SyncDeps(), wired) })
	wired.Transfers.Downloads = c.downloads
	return wired
}

func (c *Computer) CommitDeps() commit.Deps {
	wired := c.WireDeps()
	deps := c.SyncDeps()
	uploads := upload.NewUploadFile(upload.Deps{
		Uploads: wired.Transfers.Uploads, Cipher: wired.Transfers.BlobEncoder, Entries: c.State, Crypto: c.Account, Host: c.Host, Random: rand.Reader, Digests: digest.Sha256{},
	})
	return commit.Deps{
		Revisions: deps.Remote.Revisions, Format: deps.Remote.RevisionFormat, Blobs: wired.Transfers.BlobUploader, Sealer: wired.Transfers.BlobEncoder,
		Identity: c.Account, Crypto: c.Account, Uploads: uploads, Random: rand.Reader, Clock: c.Clock,
	}
}

// PullDeps returns what the pull of a vault of the computer reads, writes and reports with.
func (c *Computer) PullDeps() assembly.PullDeps {
	wired, deps := c.WireDeps(), c.SyncDeps()
	return assembly.PullDeps{
		Revisions: deps.Remote.Revisions, Format: deps.Remote.RevisionFormat, Crypto: c.Account, Host: c.Host, State: c.State,
		Unrestored: c.State, Guard: assembly.NewGuard(deps, wired), Clock: c.Clock, Health: c.NewHealth(), LazyHeavy: c.LazyHeavy,
		Retries: c.retries, Blobs: wired.Transfers.DownloadBlobs, Opener: deps.Remote.BlobDecoder, Downloads: wired.Transfers.Downloads,
		Conflicts: resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: c.Host}),
	}
}

func (c *Computer) JoinDeps() join.Deps {
	return join.Deps{Identity: c.Account, Server: c.Sessions}
}

func (c *Computer) SyncDeps() assembly.Deps {
	catalogSide := cloud.NewCatalog(c.Cloud, c.Cloud)
	return assembly.Deps{
		Crypto: c.Account, Identity: c.Account, Host: c.Host, Notes: c.Notes, Vaults: c.Vaults, State: c.State, Progress: c.State, Forget: c.State, Locker: c.State,
		Health: c.NewHealth(), Clock: c.Clock, Random: rand.Reader,
		Remote: remote.Deps{
			CatalogAccess: catalogSide, CatalogFormat: cloud.CatalogFormat{}, Cloud: catalogSide, Challenges: c.Sessions, Chain: c.Cloud, Revisions: cloud.NewRevisions(c.Cloud),
			RevisionFormat: cloud.RevisionFormat{}, BlobDecoder: blobseal.Cipher{}, Subscriptions: c.getSubscriptions(), Shop: c.Cloud,
		},
		Sharing: sharing.Deps{
			Shares: cloud.NewShares(c.Cloud, c.Cloud), ReaderChains: cloud.NewReaderChains(c.Cloud), Format: cloud.ShareFormat{}, RevisionFormat: cloud.RevisionFormat{},
			States: c.State, Owned: c.State, Box: c.Account, Folders: c.Folders,
		},
		Restore: recovery.Deps{
			Address: c.Server.URL, Epochs: c.Cloud, Mirror: c.State, Catalog: catalogSide, CatalogFormat: cloud.CatalogFormat{}, BlobLocations: cloud.NewBlobs(c.Cloud.BlobAPI),
			Unrestored: c.State,
		},
	}
}

func (c *Computer) NewSyncVault() *syncvault.SyncVault {
	return assembly.NewSyncVault(c.SyncDeps(), c.WireDeps())
}

func (c *Computer) NewSyncVaultReading(shares assembly.SharesReader) *syncvault.SyncVault {
	return assembly.NewSyncVaultReading(c.SyncDeps(), c.WireDeps(), shares)
}

func (c *Computer) Sync(ctx context.Context, id domain.VaultID) error {
	return c.NewSyncVault().Execute(ctx, id)
}

// NewPendingComputer makes a computer whose host keeps a restore of the words, with no identity and not signed
// in, as a second computer is before the plugin joins the account.
func NewPendingComputer(t *testing.T, server *Server, clock *Clock, vault string, words []string) *Computer {
	t.Helper()
	c := NewComputer(t, server, clock, hosttest.New(vault))
	c.Fake.StartRestore(words)
	return c
}

// RoundDeps returns what a round of the sync loop of the computer passes with.
func (c *Computer) RoundDeps() round.Deps {
	return round.Deps{
		Pass: c.NewSyncVault(), Host: c.Host, Links: c.State, Health: c.NewHealth(),
		Warn:     subscription.NewWarn(subscription.WarnDeps{Subscriptions: c.getSubscriptions(), Health: c.NewHealth()}),
		Describe: errorwire.GetText, Report: func(context.Context, domain.VaultID, error) {},
	}
}

// RunDeps returns what the sync loop of the computer needs, with its rounds over RoundDeps.
func (c *Computer) RunDeps(interval time.Duration, changed <-chan domain.VaultID) syncvault.RunDeps {
	return syncvault.RunDeps{
		Round: round.NewRound(c.RoundDeps()), Clock: c.Clock, Jitter: NewJitter(1), Hinted: nil,
		Interval: func() time.Duration { return interval }, Changed: changed,
	}
}

// RemovalDelay is how long a removed file is watched before its removal is sent, in the passes of the tests.
const RemovalDelay = time.Second

func (c *Computer) Spy() *SpyHost {
	if spy, isSpy := c.Host.(*SpyHost); isSpy {
		return spy
	}
	spy := NewSpyHost(c.Host, c.Notes)
	c.Host = spy
	return spy
}

func (c *Computer) DetectDeps() localchanges.DetectDeps {
	return localchanges.DetectDeps{Host: c.Host, State: c.State, Clock: c.Clock, Delay: func() time.Duration { return RemovalDelay }}
}

func (c *Computer) DeleteDeps() deletions.Deps {
	return deletions.Deps{Pending: c.State, Approvals: c.State, Health: c.NewHealth(), Clock: c.Clock}
}

func (c *Computer) PreviewDeps() preview.Deps {
	return preview.Deps{
		Heads: listheads.NewListHeads(listheads.Deps{
			Keys: catalog.NewListVaultKeys(c.CatalogDeps()),
			Heads: restore.NewListVaultHeads(restore.HeadDeps{
				Identity: c.Account, Chain: c.Cloud, Revisions: cloud.NewRevisions(c.Cloud), RevisionFormat: cloud.RevisionFormat{},
			}),
		}),
		Host: c.Host,
	}
}

func (c *Computer) RestoreDeps() restore.Deps {
	return restore.Deps{
		Address: c.Server.URL, Epochs: c.Cloud, Mirror: c.State, Catalog: cloud.NewCatalog(c.Cloud, c.Cloud), CatalogFormat: cloud.CatalogFormat{},
		Chain: c.Cloud, Identity: c.Account, Revisions: cloud.NewRevisions(c.Cloud),
		RevisionFormat: cloud.RevisionFormat{}, Blobs: cloud.NewBlobs(c.Cloud.BlobAPI), Crypto: c.Account, Host: c.Host, State: c.State, Commit: commit.NewCommitRevisions(c.CommitDeps()),
		Remove: commit.NewCommitRemovals(c.CommitDeps()), Clock: c.Clock, Unrestored: c.State, Shares: assembly.NewReadShares(c.SyncDeps()),
	}
}

// NewCloud returns the cloud adapter of this computer over the address, with the stream client that has no
// timeout, both over the network link of this computer, and refresh as the way to sign in again.
func (c *Computer) NewCloud(address string, refresh func(context.Context) error) *Cloud {
	return NewCloudFor(cloud.Config{
		Address: address, HTTP: &http.Client{Transport: c.network}, Stream: &http.Client{Transport: c.network}, Token: c.getToken, Roots: c.Roots, Now: c.Clock.Now,
		Refresh: func(ctx context.Context, _ string) error { return refresh(ctx) }, Storage: nil, StorageTimeout: 0, Serials: nil, Clock: instantClock{Clock: c.Clock}, Jitter: NewJitter(0),
	})
}

func (c *Computer) RotateDeps() rotatevaultkeys.Deps {
	return rotatevaultkeys.Deps{
		Catalog: cloud.NewCatalog(c.Cloud, c.Cloud), Format: cloud.CatalogFormat{}, Chain: c.Cloud, Crypto: c.Account, Identity: c.Account, Host: c.Host, State: c.State, Random: rand.Reader,
	}
}

func (c *Computer) ChainDeps() chaincourier.Deps {
	return chaincourier.Deps{
		Identity: c.Account, Core: c.Client, Chain: c.Cloud, Health: c.NewHealth(), Clock: c.Clock, Sightings: c.State, Endorse: endorse.NewEndorse(c.EndorseDeps()),
		Boundaries: revokebounds.NewReadBoundaries(c.BoundaryDeps()),
	}
}

func (c *Computer) EndorseDeps() endorse.Deps {
	return endorse.Deps{
		Identity: c.Account, Catalog: cloud.NewCatalog(c.Cloud, c.Cloud), CatalogFormat: cloud.CatalogFormat{}, Chain: c.Cloud, Crypto: c.Account,
		Shares: readshares.NewReadShares(c.ShareSources().Read), Revisions: cloud.NewRevisions(c.Cloud), Format: cloud.RevisionFormat{}, Random: rand.Reader,
	}
}

func (c *Computer) LinkDeps() linkcourier.Deps {
	return linkcourier.Deps{
		Core: c.Client, Relay: cloud.NewRelay(c.Server.URL, c.Server.NewHTTP()), Health: c.NewHealth(), Clock: c.Clock, Server: c.Server.URL, IsSameAddress: cloud.IsSameAddress,
	}
}

func (c *Computer) ShareDeps() share.Deps { return assembly.NewSharing(c.ShareSources()) }

func (c *Computer) ShareSources() assembly.ShareSources {
	return assembly.ShareSources{
		Read: readshares.Deps{
			Shares: cloud.NewShares(c.Cloud, c.Cloud), OwnedShares: c.State, ShareFormat: cloud.ShareFormat{}, Crypto: c.Account, Identity: c.Account, Links: c.State,
			States: c.State, Random: rand.Reader,
		},
		ReaderChains: cloud.NewReaderChains(c.Cloud), Revisions: cloud.NewRevisions(c.Cloud), RevisionFormat: cloud.RevisionFormat{}, Chain: c.Cloud,
		Health: c.NewHealth(), Clock: c.Clock,
	}
}

func (c *Computer) ReceiveDeps() receive.Deps {
	return receive.Deps{
		Shares: cloud.NewShares(c.Cloud, c.Cloud), ShareFormat: cloud.ShareFormat{}, RevisionFormat: cloud.RevisionFormat{}, Opener: blobseal.Cipher{},
		Crypto: c.Account, Box: c.Account, Identity: c.Account, Host: c.Host, Notes: c.Notes, Links: c.State,
		Records: c.State, Statuses: c.State, Vaults: c.Vaults, Folders: c.Folders, Clock: c.Clock, Locker: c.State,
	}
}

func (c *Computer) ClearRoots() {
	c.Roots = nil
	c.Cloud = c.NewCloud(c.Server.URL, c.SignIn)
}
