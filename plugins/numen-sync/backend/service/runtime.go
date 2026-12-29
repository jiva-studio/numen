package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	accountadapter "github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/besthealth"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/choicefile"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/device"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/digest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/folders"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hostvault"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/jitter"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/logging"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/loops"
	serveradapter "github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog/cataloglog"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/finalpass"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/lifecycle"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/apply"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/local"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/resolveconflict"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/revokeanswer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/contact"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share/readshares"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/shareinvite"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncdata"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/round"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/vaultstatus"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/watchchanges"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/datawire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/downloadwire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/errorwire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/invitewire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/settingswire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/sharewire"
)

const (
	defaultInterval     = 60
	defaultRemovalDelay = 60
)

var errNotConfigured = sessiondomain.ErrNoServer

// parts are the adapters the runtime builds a sync from.
type parts struct {
	identity   *accountadapter.Account
	client     *account.Client
	health     *health.Client
	reports    *besthealth.Health
	clock      ports.Clock
	vaults     *hostvault.Vaults
	state      *hoststore.State
	process    ports.ProcessKeeper
	getDataDir func() (string, error)
}

// runtime keeps the sign-in and the sync loop running against the servers of the settings server and signInServer,
// and runs them again when either address changes.
type runtime struct {
	parts    parts
	wakes    *loops.Wakes
	session  *loops.Supervisor[*Backend]
	settings *settingswire.Settings
	options  *settingswire.Options
	failures *errorwire.Failures
	choices  *choicefile.File
	switches *choicefile.Switches
}

func newRuntime(p parts) *runtime {
	p.reports = besthealth.New(p.health, logging.Warn)
	r := &runtime{
		parts: p, wakes: loops.NewWakes(p.clock), settings: settingswire.New(p.health, logging.Warn, cloud.CheckAddress),
		options: settingswire.NewOptions(defaultInterval, defaultRemovalDelay), failures: errorwire.NewFailures(), session: nil, choices: choicefile.New(p.getDataDir),
		switches: choicefile.NewSwitches(p.getDataDir),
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
	addresses := loops.Addresses{
		Sync:   r.settings.ReadServerAddress(settingswire.SettingServer, values[settingswire.SettingServer]),
		SignIn: r.settings.ReadServerAddress(settingswire.SettingSignInServer, values[settingswire.SettingSignInServer]),
	}
	r.session.Configure(addresses, settingswire.GetSessionOptions(values))
}

// clouds are the APIs of the sync server and, for the chain and the subscription, of the sign-in server.
type clouds struct {
	catalog      *cloud.CatalogAPI
	revisions    *cloud.RevisionAPI
	blobs        *cloud.BlobAPI
	account      *cloud.AccountAPI
	subscription *cloud.SubscriptionAPI
	restore      *cloud.RestoreAPI
	shares       *cloud.ShareAPI
	watch        *cloud.WatchAPI
	hints        *cloud.SubscriptionHints
}

func newClouds(cfg cloud.Config) clouds {
	return clouds{
		catalog: cloud.NewCatalogAPI(cfg), revisions: cloud.NewRevisionAPI(cfg), blobs: cloud.NewBlobAPI(cfg), account: cloud.NewAccountAPI(cfg),
		subscription: cloud.NewSubscriptionAPI(cfg), restore: cloud.NewRestoreAPI(cfg), shares: cloud.NewShareAPI(cfg), watch: cloud.NewWatchAPI(cfg), hints: nil,
	}
}

// stores are what this device keeps for the sync server at one address: the vault files and how the last call ended.
type stores struct {
	links    *hoststore.Links
	progress *hoststore.Progress
	removals *hoststore.Removals
	account  *hoststore.Account
	contact  *contact.Contact
	checked  ports.Identity
}

func (r *runtime) newSyncDeps(p parts, serverSide *serveradapter.Server, c clouds, s stores, chosen vaultstatus.Choice, choose interface{ Execute(context.Context) error }) assembly.Deps {
	catalogSide, shares, revisions := cloud.NewCatalog(c.catalog, c.catalog), cloud.NewShares(c.shares, c.blobs), cloud.NewRevisions(c.revisions)
	id, health, random, format, catalogFormat := p.identity, p.reports, loops.NewRandom(), cloud.RevisionFormat{}, cloud.CatalogFormat{}
	sealed, bodies := syncformat.New(), syncformat.NewCatalogBodies()
	return assembly.Deps{Choose: choose,
		Catalogs: groups.Catalogs{Log: cataloglog.Deps{Catalog: catalogSide, Format: catalogFormat, Bodies: bodies, Chain: c.account, Crypto: id, Identity: s.checked, Journals: s.account, Core: p.client},
			Host: p.vaults, Links: s.links, Cloud: catalogSide, Challenges: serverSide, Forget: s.links, Health: health, Random: random, Locker: s.links, Vaults: p.vaults, Errors: p.reports},
		VaultList: groups.VaultList{Host: p.vaults, State: s.links, Statuses: s.progress, Crypto: id, Identity: s.checked,
			Choice: chosen, Contact: s.contact, Errors: p.reports, Subscription: c.hints, Transfers: s.links},
		Keys: groups.Keys{Catalog: catalogSide, CatalogFormat: catalogFormat, Bodies: bodies, Chain: c.account, Crypto: id, Identity: s.checked, Host: p.vaults, Links: s.links,
			Random: random, Revisions: revisions, RevisionFormat: format, Metas: sealed, Shares: shares, ShareFormat: cloud.ShareFormat{}, Core: p.client},
		Shares: groups.Shares{ReaderChains: cloud.NewReaderChains(c.shares), Revisions: revisions, RevisionFormat: format,
			Metas: sealed, Entries: sealed, Chain: c.account, Health: health, Describe: r.failures.NewDescriber("read the keys of the readers"), Clock: p.clock, Locker: s.links,
			Read: readshares.Deps{Shares: shares, OwnedShares: s.account, ShareFormat: cloud.ShareFormat{}, Crypto: id, Identity: s.checked, Links: s.links,
				States: s.progress, Positions: sealed, Codec: sealed, Random: random}},
		ReceivedShares: groups.ReceivedShares{Shares: shares, ShareFormat: cloud.ShareFormat{}, RevisionFormat: format,
			Openers: ports.ShareOpeners{Files: ports.Openers{Blobs: blobseal.New(), Metas: sealed}, Logs: sealed}, Crypto: id, Box: id,
			Identity: s.checked, Host: p.vaults, Notes: p.vaults, State: s.links, Statuses: s.progress, Vaults: p.vaults, Clock: p.clock, Locker: s.links,
			Folders: folders.NewReceivedFolders(r.options.GetReceivedFolder)},
		Subscription: groups.Subscription{Subscriptions: cloud.NewSubscriptionAccess(c.subscription), Identity: s.checked, Health: health, Creator: p.identity,
			AccountPluginID: accountprotocol.AccountPluginID},
		Recovery: groups.Recovery{Epochs: c.restore, Mirror: s.account, Catalog: catalogSide, CatalogFormat: catalogFormat,
			BlobLocations: cloud.NewBlobs(c.blobs), Unrestored: s.links, Chain: c.account, Identity: s.checked, Revisions: revisions, RevisionFormat: format, Metas: sealed, Crypto: id,
			Host: p.vaults, State: s.links, Clock: p.clock},
	}
}

func (r *runtime) newPassDeps(p parts, c clouds, s stores) assembly.PassDeps {
	revisions, id, health, blobs, cipher := cloud.NewRevisions(c.revisions), p.identity, p.reports, cloud.NewBlobs(c.blobs), blobseal.New()
	return assembly.PassDeps{
		Passes: groups.Passes{Locker: s.links, State: s.links, Progress: s.progress, Clock: p.clock, Crypto: id, Forget: s.links, Identity: s.checked, Chain: c.account,
			Notes: p.vaults, Pauses: s.removals, Epochs: c.restore, Health: health, Unrestored: s.links, Host: p.vaults, Sent: s.links},
		Deletions: groups.Deletions{Pending: s.removals, Health: health, Clock: p.clock, Vaults: p.vaults},
		Changes: groups.Changes{Host: p.vaults, State: s.links, Sightings: s.progress, Clock: p.clock, Absences: s.progress, RemovalDelay: r.options.GetRemovalDelay, Settle: r.wakes,
			Data: hoststore.VaultData{Lister: p.vaults, Switches: r.switches, Progress: s.progress}},
		Uploads: groups.Uploads{Clock: p.clock, Uploader: c.blobs, Encoder: cipher, Uploads: cloud.NewUploader(c.blobs, p.clock.Now), Entries: s.links, Digests: digest.Sha256{},
			Revisions: revisions, RevisionFormat: cloud.RevisionFormat{}, Identity: s.checked, Crypto: id, Metas: syncformat.New(), Host: p.vaults, Random: loops.NewRandom(), Sent: s.links},
		Downloads: groups.Downloads{Blobs: blobs, Parts: blobs, Decoder: cipher, Entries: s.links, Records: s.links, Host: p.vaults, Digests: digest.Sha256{}, Clock: p.clock, Progress: s.links},
		Pull: groups.Pulls{Revisions: revisions, Format: cloud.RevisionFormat{}, Crypto: id, State: s.links, Unrestored: s.links, Guard: nil, Moves: nil,
			Clock: p.clock, Health: health, Files: local.Source{Vaults: p.vaults, IsLazyHeavy: r.options.IsOnDemand(),
				Data: hoststore.VaultData{Lister: p.vaults, Switches: r.switches, Progress: s.progress}}, Retries: apply.NewRetries(r.wakes),
			Blobs: blobs, Openers: ports.Openers{Blobs: cipher, Metas: syncformat.New()}, Downloads: nil,
			Conflicts: resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: p.vaults})},
	}
}

func (r *runtime) start(ctx context.Context, addresses loops.Addresses) (*Backend, map[string]func(context.Context) error) {
	address := addresses.Sync
	p := r.parts.withServer(address)
	s := stores{links: hoststore.NewLinks(p.state), progress: hoststore.NewProgress(p.state), removals: hoststore.NewRemovals(p.state), account: hoststore.NewAccount(p.state),
		contact: contact.New(), checked: nil}
	serverSide := serveradapter.New(serveradapter.Config{Address: addresses.SignIn, HTTP: newHTTPClient(), Now: p.clock.Now})
	signIns := groups.Session{Identity: p.identity, Server: serverSide, Health: p.reports, Clock: p.clock, Chains: p.client, Jitter: jitter.NewSystem(), Report: logging.ReportSignInFailure,
		Choices: r.choices.GetChoices(address), Host: p.vaults, Links: s.links, Keeper: p.process, Warn: logging.Warn, Forgetter: s.links, Errors: p.reports}
	chosen := signIns.NewGetChoice()
	keep, signIn, choose := signIns.NewChoosingKeep(s.contact, chosen)
	roots, rootsErr := cloud.GetRoots(address, r.options.GetEpochRoot())
	r.settings.ReportEpochRoot(ctx, rootsErr)
	c, snapshot := newClouds(cloud.Config{Address: address, SignInAddress: addresses.SignIn, HTTP: newHTTPClient(), Token: signIn.GetToken, Refresh: keep.Refresh,
		Stream: newStreamHTTPClient(), Storage: nil,
		StorageTimeout: storageIdleTimeout, Clock: p.clock, Jitter: jitter.NewSystem(), Roots: roots, Now: p.clock.Now, Serials: cloud.NewSerials(s.account, address)}), cloud.NewSnapshot(p.clock.Now)
	snapshot.Serve(c.account, c.catalog, c.subscription, c.shares, c.revisions)
	c.hints = cloud.NewSubscriptionHints(snapshot)
	push := watchchanges.NewWatchChanges(watchchanges.Deps{Hints: c.watch, SignIns: signIn.GetSignIns(), Host: p.vaults, Links: s.links, Waker: r.wakes, Snapshot: c.hints,
		Chain: p.client, Clock: p.clock, Jitter: jitter.NewSystem()})
	s.checked = signIns.NewIdentityCheck(signIn, push, snapshot)
	deps, wired := r.newSyncDeps(p, serverSide, c, s, chosen, choose), r.newPassDeps(p, c, s)
	wired.Pull.Downloads = wired.Downloads.NewDownloads()
	pass := assembly.NewSyncVault(deps, wired)
	rounds := round.NewRound(round.Deps{Pass: pass, Host: p.vaults, Links: s.links, Health: p.reports, Warn: deps.Subscription.NewWarn(), Describe: errorwire.GetDetail,
		Report: logging.ReportPassFailure, Contact: s.contact})
	loop := syncvault.NewRunSync(syncvault.RunDeps{Round: rounds, Clock: p.clock, Jitter: jitter.NewSystem(), Interval: r.options.GetInterval, Wakes: r.wakes,
		Work: wired.Changes.NewReadChanges(), Links: s.links, Stream: snapshot, SignIns: signIn.GetSignIns()})
	downloadUses := assembly.NewDownloadUses(groups.Fetch{Stage: wired.Pull.Downloads, Revisions: wired.Pull.Revisions, Format: wired.Pull.Format, Openers: wired.Pull.Openers, Blobs: wired.Pull.Blobs,
		Crypto: p.identity, Host: p.vaults, State: s.links, Shares: deps.Shares.NewReadShares(), Identity: p.identity, Chain: c.account}, p.vaults, s.links, blobseal.GetReceivedBytes)
	backend := NewBackend(deps).WithDeletions(s.removals, wired.Deletions.NewResolveDeletions()).WithTransfers(s.links, s.links).WithUnsent(syncvault.NewUnsent(pass))
	backend.Downloads = downloadwire.New(downloadUses.Fetch, downloadUses.Drop, downloadUses.List, downloadUses.Progress)
	switching := syncdata.Deps{Host: p.vaults, Data: p.vaults, Switches: r.switches, Waker: r.wakes}
	backend.Data = datawire.New(syncdata.NewListEntries(switching), syncdata.NewSetEntry(switching))
	answers := revokeanswer.NewLoop(revokeanswer.NewAnswer(revokeanswer.Deps{Core: p.client, Choice: chosen,
		Endorse: endorse.NewEndorse(deps.Keys.NewEndorseDeps(deps.Shares.NewReadShares())), Boundaries: deps.Keys.NewReadBoundaries()}), p.clock)
	backend.Vaults.SetChooser(choose)
	backend.Vaults.SetWaker(r.wakes)
	flows := map[string]func(context.Context) error{}
	syncLoops := map[string]lifecycle.Loop{
		"sign-in": keep, "revoke-answer": answers,
		"orphans": assembly.NewOrphanLoop(p.vaults, s.links, s.links, logging.Warn),
		"rotate": rotatevaultkeys.NewLoop(
			rotatevaultkeys.LoopDeps{Rotate: rotatevaultkeys.NewRotateVaultKeys(deps.Keys.NewRotateDeps()), Health: p.reports, Describe: r.failures.NewDescriber("rotate the vault keys"),
				Jitter: jitter.NewSystem(), SignIns: signIn.GetSignIns()}, p.clock, r.wakes,
		),
		"sync": loop, "watch": push,
	}
	if assembly.IsSharingBuilt {
		hub, invites := shareinvite.NewHub(), shareinvite.Deps{Relay: cloud.NewRelay(addresses.SignIn, newHTTPClient()), Health: p.reports, Clock: p.clock, Identity: p.identity,
			Device: device.Host{}, Sharing: sharewire.NewFolderSharer(deps.Shares.NewSharerUses()), Receiving: sharewire.NewInvitationReceiver(deps.ReceivedShares.NewReceiverUses()),
			Links: syncformat.New(), Random: deps.Shares.Read.Random, Server: address, IsSameAddress: cloud.IsSameAddress, Choose: choose}
		backend.Invites = invitewire.New(invitewire.NewLinks(assembly.NewLinkUses(invites, hub)), invitewire.NewRequests(assembly.NewRequestUses(invites, hub)),
			invitewire.NewJoins(assembly.NewJoinUses(invites, hub, logging.Warn)))
		flows["share-invite"] = shareinvite.NewCourier(hub).Execute
	}
	life := assembly.NewLifecycle(finalpass.Deps{Pass: pass, Host: p.vaults, State: s.links, Clock: p.clock, IsUnreachable: cloud.IsUnreachable}, syncLoops, logging.ReportLoopEnd)
	backend.Lifecycle.Use(life)
	flows["downloads"] = func(ctx context.Context) error { <-ctx.Done(); backend.Downloads.Close(); return ctx.Err() }
	flows["lifecycle"] = life.Execute
	return backend, flows
}

func (p parts) withServer(address string) parts {
	p.state = p.state.WithServer(address)
	return p
}
