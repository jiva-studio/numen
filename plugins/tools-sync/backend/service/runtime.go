package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/groups"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	accountadapter "github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/besthealth"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/device"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/folders"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hostvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/jitter"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/logging"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/loops"
	serveradapter "github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chainloop"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/finalpass"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/join"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/lifecycle"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/linkcourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/resolveconflict"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share/readshares"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/shareinvite"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/round"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/watchchanges"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/downloadwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/errorwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/invitewire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/settingswire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/sharewire"
)

const (
	defaultInterval     = 30
	defaultRemovalDelay = 60
	wakeBuffer          = 16
)

var errNotConfigured = sessiondomain.ErrNoServer

// parts are the adapters the runtime builds a sync from.
type parts struct {
	identity *accountadapter.Account
	client   *account.Client
	health   *health.Client
	clock    clock.System
	vaults   *hostvault.Vaults
	state    *hoststore.State
}

// runtime keeps the sign-in, the restore of an identity and the sync loop running against the server of the
// setting server, and runs them again when that address changes.
type runtime struct {
	parts    parts
	wakes    *loops.Wakes
	hints    *loops.Wakes
	session  *loops.Supervisor[*Backend]
	settings *settingswire.Settings
	options  *settingswire.Options
	failures *errorwire.Failures
}

func newRuntime(p parts) *runtime {
	r := &runtime{
		parts: p, wakes: loops.NewWakes(wakeBuffer), hints: loops.NewWakes(wakeBuffer), settings: settingswire.New(p.health, logging.Warn, cloud.CheckAddress),
		options: settingswire.NewOptions(defaultInterval, defaultRemovalDelay), failures: errorwire.NewFailures(), session: nil,
	}
	r.session = loops.NewSupervisor(r.start)
	return r
}

func (r *runtime) wake(vault domain.VaultID) { r.wakes.Wake(vault) }

func (r *runtime) stop() { r.session.Stop() }

func (r *runtime) getBackend() (*Backend, error) {
	backend, isStarted := r.session.Get()
	if !isStarted {
		return nil, errNotConfigured
	}
	return backend, nil
}

func (r *runtime) configure(values map[string]string) {
	r.options.Set(values)
	r.session.Configure(r.settings.ReadServerAddress(values[settingswire.SettingServer]), settingswire.GetSessionOptions(values))
}

// clouds are the APIs of the sync server at one address.
type clouds struct {
	catalog      *cloud.CatalogAPI
	revisions    *cloud.RevisionAPI
	blobs        *cloud.BlobAPI
	account      *cloud.AccountAPI
	subscription *cloud.SubscriptionAPI
	restore      *cloud.RestoreAPI
	shares       *cloud.ShareAPI
	watch        *cloud.WatchAPI
}

func newClouds(cfg cloud.Config) clouds {
	return clouds{
		catalog: cloud.NewCatalogAPI(cfg), revisions: cloud.NewRevisionAPI(cfg), blobs: cloud.NewBlobAPI(cfg), account: cloud.NewAccountAPI(cfg),
		subscription: cloud.NewSubscriptionAPI(cfg), restore: cloud.NewRestoreAPI(cfg), shares: cloud.NewShareAPI(cfg), watch: cloud.NewWatchAPI(cfg),
	}
}

// stores are the files of the vaults kept for the sync server at one address.
type stores struct {
	links    *hoststore.Links
	progress *hoststore.Progress
	removals *hoststore.Removals
	account  *hoststore.Account
}

func newStores(state *hoststore.State) stores {
	return stores{links: hoststore.NewLinks(state), progress: hoststore.NewProgress(state), removals: hoststore.NewRemovals(state), account: hoststore.NewAccount(state)}
}

func (r *runtime) newSyncDeps(address string, p parts, serverSide *serveradapter.Server, c clouds, s stores) assembly.Deps {
	catalogSide, shares, revisions := cloud.NewCatalog(c.catalog, c.catalog), cloud.NewShares(c.shares, c.blobs), cloud.NewRevisions(c.revisions)
	id, health, random, format, catalogFormat := p.identity, p.getHealth(), loops.NewRandom(), cloud.RevisionFormat{}, cloud.CatalogFormat{}
	return assembly.Deps{
		Catalogs: groups.Catalogs{Access: catalogSide, Format: catalogFormat, Chain: c.account, Crypto: id, Identity: id, Host: p.vaults, Links: s.links,
			Journals: s.account, Cloud: catalogSide, Challenges: serverSide, Forget: s.links, Health: health, Random: random, Locker: s.links, Vaults: p.vaults},
		VaultList: groups.VaultList{Host: p.vaults, State: s.links, Statuses: s.progress, Crypto: id, Locker: s.links, Cloud: catalogSide, Identity: id, Chain: c.account},
		Keys: groups.Keys{Catalog: catalogSide, CatalogFormat: catalogFormat, Chain: c.account, Crypto: id, Identity: id, Host: p.vaults, Links: s.links,
			Random: random, Revisions: revisions, RevisionFormat: format, Shares: shares, ShareFormat: cloud.ShareFormat{}},
		Shares: groups.Shares{ReaderChains: cloud.NewReaderChains(c.shares), Revisions: revisions, RevisionFormat: format, Chain: c.account, Health: health, Clock: p.clock,
			Read: readshares.Deps{Shares: shares, OwnedShares: s.account, ShareFormat: cloud.ShareFormat{}, Crypto: id, Identity: id, Links: s.links, States: s.progress, Random: random}},
		ReceivedShares: groups.ReceivedShares{Shares: shares, ShareFormat: cloud.ShareFormat{}, RevisionFormat: format, Opener: blobseal.Cipher{}, Crypto: id, Box: id,
			Identity: id, Host: p.vaults, Notes: p.vaults, State: s.links, Statuses: s.progress, Vaults: p.vaults, Clock: p.clock, Locker: s.links,
			Folders: folders.NewReceivedFolders(r.options.GetReceivedFolder)},
		Subscription: groups.Subscription{Subscriptions: cloud.NewSubscriptionAccess(c.subscription), Shop: c.subscription, Identity: id, Health: health},
		Recovery: groups.Recovery{Address: address, Epochs: c.restore, Mirror: s.account, Catalog: catalogSide, CatalogFormat: catalogFormat,
			BlobLocations: cloud.NewBlobs(c.blobs), Unrestored: s.links, Chain: c.account, Identity: id, Revisions: revisions, RevisionFormat: format, Crypto: id,
			Host: p.vaults, State: s.links, Clock: p.clock},
	}
}

func (r *runtime) newPassDeps(p parts, c clouds, s stores) assembly.PassDeps {
	revisions, id, health, blobs := cloud.NewRevisions(c.revisions), p.identity, p.getHealth(), cloud.NewBlobs(c.blobs)
	return assembly.PassDeps{
		Passes: groups.Passes{Locker: s.links, State: s.links, Progress: s.progress, Clock: p.clock, Crypto: id, Forget: s.links, Identity: id, Chain: c.account,
			Notes: p.vaults, Pauses: s.removals, Epochs: c.restore, Health: health, Unrestored: s.links, Host: p.vaults},
		Deletions: groups.Deletions{Pending: s.removals, Approvals: s.removals, Health: health, Clock: p.clock},
		Changes:   groups.Changes{Host: p.vaults, State: s.links, Sightings: s.progress, Clock: p.clock, Absences: s.progress, RemovalDelay: r.options.GetRemovalDelay},
		Uploads: groups.Uploads{Clock: p.clock, Uploader: c.blobs, Encoder: blobseal.Cipher{}, Uploads: cloud.NewUploader(c.blobs, p.clock.Now), Entries: s.links,
			Digests: digest.Sha256{}, Revisions: revisions, RevisionFormat: cloud.RevisionFormat{}, Identity: id, Crypto: id, Host: p.vaults, Random: loops.NewRandom()},
		Downloads: groups.Downloads{Blobs: blobs, Decoder: blobseal.Cipher{}, Entries: s.links, Records: s.links, Host: p.vaults, Digests: digest.Sha256{}},
		Pull: groups.Pulls{Revisions: revisions, Format: cloud.RevisionFormat{}, Crypto: id, Host: p.vaults, State: s.links, Unrestored: s.links, Guard: nil,
			Clock: p.clock, Health: health, LazyHeavy: r.options.IsOnDemand(), Retries: nil, Blobs: blobs, Opener: blobseal.Cipher{}, Downloads: nil,
			Conflicts: resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: p.vaults})},
	}
}

func (r *runtime) start(ctx context.Context, address string) (*Backend, map[string]func(context.Context) error) {
	p := r.parts.withServer(address)
	s := newStores(p.state)
	serverSide := serveradapter.New(serveradapter.Config{Address: address, HTTP: newHTTPClient(), Now: p.clock.Now})
	signIns := groups.Session{Identity: p.identity, Server: serverSide, Health: p.getHealth(), Clock: p.clock, Chains: p.client,
		Jitter: jitter.NewSystem(), Report: logging.ReportSignInFailure}
	keep, signIn := signIns.NewKeep()
	roots, rootsErr := cloud.GetRoots(address, r.options.GetEpochRoot())
	r.settings.ReportEpochRoot(ctx, rootsErr)
	c := newClouds(cloud.Config{Address: address, HTTP: newHTTPClient(), Token: signIn.GetToken, Refresh: keep.Refresh, Stream: newStreamHTTPClient(), Storage: nil,
		StorageTimeout: requestTimeout, Clock: p.clock, Jitter: jitter.NewSystem(), Roots: roots, Now: p.clock.Now, Serials: cloud.NewSerials(s.account, address)})
	deps, wired := r.newSyncDeps(address, p, serverSide, c, s), r.newPassDeps(p, c, s)
	wired.Pull.Downloads = wired.Downloads.NewDownloads()
	pass := assembly.NewSyncVault(deps, wired)
	rounds := round.NewRound(round.Deps{Pass: pass, Host: p.vaults, Links: s.links, Health: p.getHealth(), Warn: deps.Subscription.NewWarn(), Describe: errorwire.GetText,
		Report: logging.ReportPassFailure})
	loop := syncvault.NewRunSync(syncvault.RunDeps{Round: rounds, Clock: p.clock, Jitter: jitter.NewSystem(), Interval: r.options.GetInterval, Changed: r.wakes.WatchVaults(),
		Hinted: r.hints.WatchVaults()})
	push := watchchanges.NewWatchChanges(watchchanges.Deps{Hints: c.watch, SignIns: signIn, Host: p.vaults, Links: s.links, Waker: r.hints, Clock: p.clock, Jitter: jitter.NewSystem()})
	watch := join.NewWatch(join.NewJoin(join.Deps{Identity: p.identity, Server: serverSide}), p.clock)
	fetch := fetchfile.NewFetchFile(fetchfile.Deps{Stage: wired.Pull.Downloads, Revisions: wired.Pull.Revisions, Format: wired.Pull.Format, Opener: wired.Pull.Opener,
		Blobs: wired.Pull.Blobs, Crypto: p.identity, Host: p.vaults, State: s.links, Shares: deps.Shares.NewReadShares(), Identity: p.identity, Chain: c.account})
	downloads := downloadwire.New(assembly.NewDownloadUses(fetch, p.vaults, s.links, blobseal.GetReceivedBytes))
	hub := shareinvite.NewHub()
	invites := shareinvite.Deps{Relay: cloud.NewRelay(address, newHTTPClient()), Health: p.getHealth(), Clock: p.clock, Identity: p.identity, Device: device.Host{},
		Sharing: sharewire.NewFolderSharer(deps.Shares.NewSharerUses()), Receiving: sharewire.NewInvitationReceiver(deps.ReceivedShares.NewReceiverUses()),
		Random: deps.Shares.Read.Random, Server: address, IsSameAddress: cloud.IsSameAddress}
	backend := NewBackend(deps).
		WithInvites(invitewire.New(
			invitewire.NewLinks(assembly.NewLinkUses(invites, hub)), invitewire.NewRequests(assembly.NewRequestUses(invites, hub)),
			invitewire.NewJoins(assembly.NewJoinUses(invites, hub)),
		)).
		WithDeletions(s.removals, wired.Deletions.NewResolveDeletions()).
		WithTransfers(s.links, s.links).
		WithAccountData(accountdata.Deps{Identity: p.identity, Challenges: serverSide, Account: c.account, Deletion: signIn})
	life := lifecycle.NewLifecycle(lifecycle.Deps{Pass: pass, Loop: loop, Stream: loops.IdleStream{}, IsUnreachable: cloud.IsUnreachable,
		FinalPass: finalpass.NewFinalPass(finalpass.Deps{Pass: pass, Host: p.vaults, State: s.links, Clock: p.clock, IsUnreachable: cloud.IsUnreachable})})
	backend.Downloads = downloads
	backend.Lifecycle.Use(life)
	chain := chaincourier.Deps{Identity: p.identity, Core: p.client, Chain: c.account, Health: p.getHealth(), Clock: p.clock, Sightings: s.account,
		Endorse: endorse.NewEndorse(deps.Keys.NewEndorseDeps(deps.Shares.NewReadShares())), Boundaries: deps.Keys.NewReadBoundaries()}
	loopsOf := map[string]func(context.Context) error{
		"sign-in": keep.Execute, "restore": watch.Execute,
		"link":         p.newLinkCourier(address).Execute,
		"chain":        chainloop.NewLoop(chainloop.Deps{Publish: chaincourier.NewPublish(chain), Adopt: chaincourier.NewAdopt(chain), Clock: p.clock, Health: p.getHealth()}).Execute,
		"share-invite": shareinvite.NewCourier(hub).Execute,
		"downloads":    func(ctx context.Context) error { <-ctx.Done(); downloads.Close(); return ctx.Err() },
		"lifecycle":    func(ctx context.Context) error { <-ctx.Done(); return errors.Join(ctx.Err(), life.Close()) },
		"rotate":       rotatevaultkeys.NewLoop(rotatevaultkeys.LoopDeps{Deps: deps.Keys.NewRotateDeps(), Health: p.getHealth()}, p.clock).Execute,
		"sync":         loop.Execute,
		"watch":        push.Execute,
	}
	return backend, loopsOf
}

func (p parts) newLinkCourier(address string) *linkcourier.Courier {
	return linkcourier.NewCourier(linkcourier.Deps{Core: p.client, Relay: cloud.NewRelay(address, newHTTPClient()), Health: p.getHealth(), Clock: p.clock, Server: address,
		IsSameAddress: cloud.IsSameAddress})
}

func (p parts) getHealth() ports.Health { return besthealth.New(p.health, logging.Warn) }

func (p parts) withServer(address string) parts {
	p.state = p.state.WithServer(address)
	return p
}
