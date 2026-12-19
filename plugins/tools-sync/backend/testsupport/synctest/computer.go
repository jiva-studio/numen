package synctest

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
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
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/groups"
	domainsession "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	accountadapter "github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/folders"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	serveradapter "github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/vaultnames"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/restoretest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog/cataloglog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/commit"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/download"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listheads"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/localchanges"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/pull/apply"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/resolveconflict"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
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
	signIns        *signin.Count
	downloadsOnce  sync.Once
	downloads      *download.DownloadFile
	retries        *apply.Retries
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
	if _, err := restoretest.Complete(t.Context(), c.Client, c.SignAsRecoveryForAccount, server.AccountURL, server.NewHTTP(), clock.Now); err != nil {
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
	if _, err := restoretest.Complete(t.Context(), c.Client, c.SignAsRecoveryForAccount, server.AccountURL, server.NewHTTP(), clock.Now); err != nil {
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
	fake := accounttest.NewFake(t, accountprotocol.SignInPluginID)
	fake.SetClock(clock)
	fake.SetRevokeAnswerers(accountprotocol.SignInPluginID)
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
	network := server.newLink()
	web := &http.Client{Transport: network}
	receivedRoot := t.TempDir()
	c := &Computer{
		Clock: clock, Server: server, Fake: fake, Client: client, Health: healthHost, Vaults: root, Host: host, Notes: host,
		Cloud: nil, Roots: server.getRoots(), State: nil,
		LazyHeavy: false, Folders: folders.NewReceivedFolders(func() string { return receivedRoot }), token: atomic.Value{}, signIns: signin.NewCount(),
		network: network, downloadsOnce: sync.Once{}, downloads: nil, retries: apply.NewRetries(nil), subscriptions: nil,
		Account:        accountadapter.New(client),
		Sessions:       serveradapter.New(serveradapter.Config{Address: server.AccountURL, HTTP: web, Now: clock.Now}),
		healthEndpoint: healthEndpoint,
	}
	c.State = NewState(hoststore.New(c.Host).WithServer(server.URL))
	c.token.Store("")
	c.Cloud = c.NewCloud(server.URL, c.SignIn)
	return c
}

// GetToken returns the session token of the last sign-in, or an empty string before one.
func (c *Computer) GetToken() string {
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
	c.signIns.AddSignIn()
	return nil
}

// SignInAsAccount signs the device in at the account server as Numen Account signs it in, and returns the token of that session,
// which may write the chain and delete the account where a session of Sync may only read.
func (c *Computer) SignInAsAccount(ctx context.Context) (string, error) {
	public, err := c.Account.GetPublicIdentity(ctx)
	if err != nil {
		return "", err
	}
	signIn := accountclient.NewSignInClient(c.Server.AccountURL, c.Server.NewHTTP(), c.Clock.Now)
	challenge, err := signIn.GetChallenge(ctx, public.DeviceSignKey)
	if err != nil {
		return "", err
	}
	signature, err := c.Fake.SignForPlugin(accountprotocol.AccountPluginID, challenge.Message)
	if err != nil {
		return "", err
	}
	opened, err := signIn.SignIn(ctx, accountclient.Proof{ChallengeID: challenge.ID, DeviceSignKey: public.DeviceSignKey, Signature: signature, Chain: public.Chain})
	if err != nil {
		return "", err
	}
	return opened.Token, nil
}

// SignAsRecoveryForAccount signs the message with the recovery key of the pending restore as Numen Account signs it.
func (c *Computer) SignAsRecoveryForAccount(message []byte) ([]byte, error) {
	return c.Fake.SignRecoveryForPlugin(accountprotocol.AccountPluginID, message)
}

func (c *Computer) AddVault(t *testing.T, name string) {
	t.Helper()
	if _, err := c.Vaults.AddVault(t.Context(), "/vaults/"+name, name); err != nil {
		t.Fatal(err)
	}
}

func (c *Computer) NewHTTP() *http.Client { return &http.Client{Transport: c.network} }

func (c *Computer) NewHealth() *health.Client { return health.NewClient(c.healthEndpoint) }

func (c *Computer) CatalogDeps() catalog.Deps { return c.SyncDeps().Catalogs.NewCatalogDeps() }

func (c *Computer) LocalChangesDeps() localchanges.Deps {
	return localchanges.Deps{Host: c.Host, State: c.State, Clock: c.Clock, Settle: nil}
}

func (c *Computer) WireDeps() assembly.PassDeps {
	revisions := cloud.NewRevisions(c.Cloud)
	return assembly.PassDeps{
		Passes: groups.Passes{
			Locker: c.State, State: c.State, Progress: c.State, Clock: c.Clock, Crypto: c.Account, Forget: c.State, Identity: c.Account, Chain: c.Cloud, Notes: c.Notes,
			Pauses: c.State, Epochs: c.Cloud, Health: c.NewHealth(), Unrestored: c.State, Host: c.Host, Sent: c.State,
		},
		Deletions: c.getDeletions(),
		Changes: groups.Changes{
			Host: c.Host, State: c.State, Sightings: c.State, Clock: c.Clock, Absences: c.State, RemovalDelay: func() time.Duration { return RemovalDelay }, Settle: nil,
		},
		Uploads: c.getUploads(revisions), Downloads: c.getDownloads(), Pull: c.PullDeps(),
	}
}

func (c *Computer) getDeletions() groups.Deletions {
	return groups.Deletions{Pending: c.State, Health: c.NewHealth(), Clock: c.Clock, Vaults: c.Host}
}

func (c *Computer) getUploads(revisions ports.RevisionHistory) groups.Uploads {
	return groups.Uploads{
		Uploader: c.Cloud, Encoder: blobseal.New(), Uploads: cloud.NewUploader(c.Cloud.BlobAPI, c.Clock.Now), Entries: c.State, Digests: digest.Sha256{},
		Revisions: revisions, RevisionFormat: cloud.RevisionFormat{}, Identity: c.Account, Crypto: c.Account, Metas: syncformat.New(), Host: c.Host, Random: rand.Reader, Clock: c.Clock, Sent: c.State,
	}
}

func (c *Computer) getDownloads() groups.Downloads {
	blobs := cloud.NewBlobs(c.Cloud.BlobAPI)
	return groups.Downloads{Blobs: blobs, Parts: blobs, Decoder: blobseal.New(), Entries: c.State, Records: c.State, Host: c.Host, Digests: digest.Sha256{}, Clock: c.Clock, Progress: c.State}
}

func (c *Computer) getDownloadFile() *download.DownloadFile {
	c.downloadsOnce.Do(func() { c.downloads = c.getDownloads().NewDownloads() })
	return c.downloads
}

func (c *Computer) CommitDeps() commit.Deps {
	return c.getUploads(cloud.NewRevisions(c.Cloud)).NewCommitDeps()
}

// NewUploadFile returns the upload of the body of one file of the computer, the one its pulls drop kept uploads with.
func (c *Computer) NewUploadFile() *upload.UploadFile {
	return c.getUploads(cloud.NewRevisions(c.Cloud)).NewUploadFile()
}

// PullDeps returns what the pull of a vault of the computer reads, writes and reports with.
func (c *Computer) PullDeps() groups.Pulls {
	return groups.Pulls{
		Revisions: cloud.NewRevisions(c.Cloud), Format: cloud.RevisionFormat{}, Crypto: c.Account, Host: c.Host, State: c.State,
		Unrestored: c.State, Guard: c.getDeletions().NewGuard(), Clock: c.Clock, Health: c.NewHealth(), LazyHeavy: c.LazyHeavy,
		Retries: c.retries, Blobs: cloud.NewBlobs(c.Cloud.BlobAPI), Openers: ports.Openers{Blobs: blobseal.New(), Metas: syncformat.New()}, Downloads: c.getDownloadFile(),
		Conflicts: resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: c.Host}),
	}
}

func (c *Computer) SyncDeps() assembly.Deps {
	catalogSide, shares, revisions := cloud.NewCatalog(c.Cloud, c.Cloud), cloud.NewShares(c.Cloud, c.Cloud), cloud.NewRevisions(c.Cloud)
	return assembly.Deps{
		Catalogs: groups.Catalogs{
			Log: cataloglog.Deps{Catalog: catalogSide, Format: cloud.CatalogFormat{}, Bodies: syncformat.NewCatalogBodies(), Chain: c.Cloud, Crypto: c.Account, Identity: c.Account,
				Journals: c.State, Core: c.Client},
			Host: c.Host, Links: c.State, Cloud: catalogSide, Challenges: c.Sessions, Forget: c.State, Health: c.NewHealth(), Random: rand.Reader, Locker: c.State, Vaults: c.Vaults, Errors: nil,
		},
		VaultList: groups.VaultList{
			Host: c.Host, State: c.State, Statuses: c.State, Crypto: c.Account, Identity: c.Account, Choice: nil, Contact: nil, Errors: nil, Subscription: nil,
			Transfers: c.State,
		},
		Keys: groups.Keys{
			Catalog: catalogSide, CatalogFormat: cloud.CatalogFormat{}, Bodies: syncformat.NewCatalogBodies(), Chain: c.Cloud, Crypto: c.Account, Identity: c.Account, Host: c.Host,
			Links: c.State, Random: rand.Reader, Revisions: revisions, RevisionFormat: cloud.RevisionFormat{}, Metas: syncformat.New(), Shares: shares, ShareFormat: cloud.ShareFormat{},
		},
		Shares: c.ShareSources(),
		ReceivedShares: groups.ReceivedShares{
			Shares: shares, ShareFormat: cloud.ShareFormat{}, RevisionFormat: cloud.RevisionFormat{},
			Openers: ports.ShareOpeners{Files: ports.Openers{Blobs: blobseal.New(), Metas: syncformat.New()}, Logs: syncformat.New()}, Crypto: c.Account, Box: c.Account,
			Identity: c.Account, Host: c.Host, Notes: c.Notes, State: c.State, Statuses: c.State, Vaults: c.Vaults, Folders: c.Folders, Clock: c.Clock, Locker: c.State,
		},
		Subscription: groups.Subscription{Subscriptions: c.getSubscriptions(), Identity: c.Account, Health: c.NewHealth()},
		Recovery: groups.Recovery{
			Epochs: c.Cloud, Mirror: c.State, Catalog: catalogSide, CatalogFormat: cloud.CatalogFormat{}, BlobLocations: cloud.NewBlobs(c.Cloud.BlobAPI),
			Unrestored: c.State, Chain: c.Cloud, Identity: c.Account, Revisions: revisions, RevisionFormat: cloud.RevisionFormat{}, Metas: syncformat.New(), Crypto: c.Account, Host: c.Host,
			State: c.State, Clock: c.Clock,
		},
		Choose: nil,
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
		Describe: errorwire.GetText, Report: func(context.Context, domain.VaultID, error) {}, Contact: nil,
	}
}

// RunDeps returns what the sync loop of the computer needs, with its rounds over RoundDeps and the stream of hints closed.
func (c *Computer) RunDeps(interval time.Duration, wakes syncvault.Wakes) syncvault.RunDeps {
	return syncvault.RunDeps{
		Round: round.NewRound(c.RoundDeps()), Clock: c.Clock, Jitter: NewJitter(1), Interval: func() time.Duration { return interval }, Wakes: wakes,
		Work: c.WireDeps().Changes.NewReadChanges(), Links: c.State, Stream: cloud.NewSnapshot(c.Clock.Now), SignIns: c.signIns,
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
	return localchanges.DetectDeps{Host: c.Host, State: c.State, Clock: c.Clock, Delay: func() time.Duration { return RemovalDelay }, Settle: nil}
}

func (c *Computer) DeleteDeps() deletions.Deps {
	return deletions.Deps{Pending: c.State, Health: c.NewHealth(), Clock: c.Clock, Vaults: c.Host}
}

func (c *Computer) PreviewDeps() preview.Deps {
	return preview.Deps{
		Heads: listheads.NewListHeads(listheads.Deps{Keys: catalog.NewListVaultKeys(c.CatalogDeps()), Heads: c.SyncDeps().Keys.NewListVaultHeads()}),
		Host:  c.Host,
	}
}

func (c *Computer) RestoreDeps() restore.VaultDeps { return c.RestoreDepsOver(c.SyncDeps().Recovery) }

// RestoreDepsOver returns the dependencies of the recovery of a vault built over recovery.
func (c *Computer) RestoreDepsOver(recovery groups.Recovery) restore.VaultDeps {
	shares := readshares.NewReadShares(c.ShareSources().Read)
	return recovery.NewVaultDeps(commit.NewCommitRevisions(c.CommitDeps()), commit.NewCommitRemovals(c.CommitDeps()), shares)
}

// NewCloud returns the cloud adapter of this computer over the address, with the stream client that has no
// timeout, both over the network link of this computer, and refresh as the way to sign in again.
func (c *Computer) NewCloud(address string, refresh func(context.Context) error) *Cloud {
	return NewCloudFor(cloud.Config{
		Address: address, SignInAddress: c.Server.AccountURL, HTTP: &http.Client{Transport: c.network}, Stream: &http.Client{Transport: c.network}, Token: c.GetToken, Roots: c.Roots, Now: c.Clock.Now,
		Refresh: func(ctx context.Context, _ string) error { return refresh(ctx) }, Storage: nil, StorageTimeout: 0, Serials: nil, Clock: instantClock{Clock: c.Clock}, Jitter: NewJitter(0),
	})
}

func (c *Computer) RotateDeps() rotatevaultkeys.Deps { return c.SyncDeps().Keys.NewRotateDeps() }

func (c *Computer) EndorseDeps() endorse.Deps {
	return c.SyncDeps().Keys.NewEndorseDeps(readshares.NewReadShares(c.ShareSources().Read))
}

func (c *Computer) ShareDeps() share.Deps { return c.ShareSources().NewShareDeps() }

func (c *Computer) ShareSources() groups.Shares {
	return groups.Shares{
		Read: readshares.Deps{
			Shares: cloud.NewShares(c.Cloud, c.Cloud), OwnedShares: c.State, ShareFormat: cloud.ShareFormat{}, Crypto: c.Account, Identity: c.Account, Links: c.State,
			States: c.State, Positions: syncformat.New(), Codec: syncformat.New(), Random: rand.Reader,
		},
		ReaderChains: cloud.NewReaderChains(c.Cloud), Revisions: cloud.NewRevisions(c.Cloud), RevisionFormat: cloud.RevisionFormat{}, Metas: syncformat.New(), Entries: syncformat.New(), Chain: c.Cloud,
		Health: c.NewHealth(), Clock: c.Clock,
	}
}

func (c *Computer) ReceiveDeps() receive.Deps { return c.SyncDeps().ReceivedShares.NewReceiveDeps() }

func (c *Computer) ClearRoots() {
	c.Roots = nil
	c.Cloud = c.NewCloud(c.Server.URL, c.SignIn)
}
