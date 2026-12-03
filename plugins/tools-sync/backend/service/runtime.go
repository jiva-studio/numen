package service

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/downloadwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/invitewire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/sharewire"
	"strconv"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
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
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/endorse"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/join"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/lifecycle"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/linkcourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/resolveconflict"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/rotatevaultkeys"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/shareinvite"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/watchchanges"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/errorwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/settingswire"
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
	parts      parts
	wakes      *loops.Wakes
	hints      *loops.Wakes
	interval   *loops.Interval
	removal    *loops.Interval
	received   *loops.Text
	session    *loops.Supervisor[*Backend]
	isOnDemand loops.Flag
	settings   *settingswire.Settings
	epochRoot  *loops.Text
	failures   *errorwire.Failures
}

func newRuntime(p parts) *runtime {
	r := &runtime{
		parts: p, wakes: loops.NewWakes(wakeBuffer), hints: loops.NewWakes(wakeBuffer), interval: loops.NewInterval(defaultInterval), removal: loops.NewInterval(defaultRemovalDelay),
		received: loops.NewText(), settings: settingswire.New(p.health, logging.Warn, cloud.CheckAddress),
		epochRoot: loops.NewText(), failures: errorwire.NewFailures(), isOnDemand: loops.Flag{}, session: nil,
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
	r.interval.Set(values[settingInterval])
	r.removal.Set(values[settingRemovalDelay])
	r.received.Set(values[settingReceivedFolder])
	r.epochRoot.Set(values[settingswire.SettingEpochRoot])
	r.isOnDemand.Set(isOnDemandOn(values))
	r.session.Configure(r.settings.ReadServerAddress(values[settingswire.SettingServer]), getSessionOptions(values))
}

func isOnDemandOn(values map[string]string) bool { return values[settingOnDemand] != "false" }

func getSessionOptions(values map[string]string) string {
	return values[settingswire.SettingEpochRoot] + "\x00" + strconv.FormatBool(isOnDemandOn(values))
}

func (r *runtime) start(ctx context.Context, address string) (*Backend, map[string]func(context.Context) error) {
	p := r.parts.withServer(address)
	serverSide := serveradapter.New(serveradapter.Config{Address: address, HTTP: newHTTPClient(), Now: p.clock.Now})
	keep := session.NewKeep(session.Deps{Identity: p.identity, Server: serverSide, Health: p.getHealth(), Clock: p.clock, Chains: p.client,
		Jitter: jitter.NewSystem(), Report: logging.ReportSignInFailure})
	roots, rootsErr := cloud.GetRoots(address, r.epochRoot.Get())
	r.settings.ReportEpochRoot(ctx, rootsErr)
	cloudSide := cloud.New(cloud.Config{
		Address: address, HTTP: newHTTPClient(), Token: keep.GetToken, Refresh: keep.Refresh, Stream: newStreamHTTPClient(),
		Storage: nil, StorageTimeout: requestTimeout, Clock: p.clock, Jitter: jitter.NewSystem(),
		Roots: roots, Now: p.clock.Now, Serials: cloud.NewSerials(p.state, address),
	})
	catalogSide, revisions, billing := cloud.NewCatalog(cloudSide, cloudSide), cloud.NewRevisions(cloudSide), cloud.NewSubscriptionAccess(cloudSide)
	deps := syncvault.Deps{
		CatalogAccess: catalogSide, CatalogFormat: cloud.CatalogFormat{},
		Chain: cloudSide, Revisions: revisions, RevisionFormat: cloud.RevisionFormat{}, BlobDecoder: blobseal.Cipher{}, Crypto: p.identity, Identity: p.identity,
		Host: p.vaults, Notes: p.vaults, State: p.state, Progress: p.state, Health: p.getHealth(), Clock: p.clock, Random: loops.NewRandom(), Subscriptions: billing, Shop: cloudSide, Pauses: p.state,
		Shares: cloud.NewShares(cloudSide, cloudSide), ShareFormat: cloud.ShareFormat{}, ShareRevisionFormat: cloud.RevisionFormat{}, ShareStates: p.state, Box: p.identity, Vaults: p.vaults,
		Folders: folders.NewReceivedFolders(r.received.Get), Forget: p.state, Cloud: catalogSide, Challenges: serverSide, Locker: p.state,
		Restore: syncvault.RestoreDeps{Address: address, Epochs: cloudSide, Mirror: p.state, Catalog: catalogSide, CatalogFormat: cloud.CatalogFormat{}, BlobLocations: cloud.NewBlobs(cloudSide)},
	}
	wired := assembly.PassDeps{
		Deps: deps, BlobUploader: cloudSide,
		BlobEncoder: blobseal.Cipher{}, Uploads: cloud.NewUploader(cloudSide, p.clock.Now), UploadEntries: p.state, DownloadBlobs: cloud.NewBlobs(cloudSide),
		DownloadEntries: p.state, Pending: p.state, Approvals: p.state, Absences: p.state, RemovalDelay: r.removal.Get,
		Digests: digest.Sha256{}, Conflicts: resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: p.vaults}), LazyHeavy: r.isOnDemand.IsOn(), Downloads: nil, Retries: nil,
	}
	wired.Downloads = assembly.NewDownloads(wired)
	pass := assembly.NewSyncVault(wired)
	loop := syncvault.NewRunSync(syncvault.RunDeps{
		Pass: pass, Host: p.vaults, State: p.state, Health: p.getHealth(), Clock: p.clock, Jitter: jitter.NewSystem(), Hinted: r.hints.WatchVaults(),
		Warn:     subscription.NewWarn(subscription.WarnDeps{Subscriptions: billing, Health: p.getHealth()}),
		Interval: r.interval.Get, Changed: r.wakes.WatchVaults(), Describe: errorwire.GetText, Report: logging.ReportPassFailure,
	})
	push := watchchanges.NewWatchChanges(watchchanges.Deps{Hints: cloudSide, SignIns: keep, Host: p.vaults, Links: p.state, Waker: r.hints, Clock: p.clock, Jitter: jitter.NewSystem()})
	watch := join.NewWatch(join.NewJoin(join.Deps{Identity: p.identity, Server: serverSide}), p.clock)
	fetch := fetchfile.NewFetchFile(fetchfile.Deps{
		Stage: wired.Downloads, Revisions: revisions, Format: wired.RevisionFormat, Opener: deps.BlobDecoder, Blobs: wired.DownloadBlobs, Crypto: p.identity, Host: p.vaults, State: p.state,
		Shares: share.NewReadShares(assembly.NewShareDeps(deps)), Identity: p.identity, Chain: cloudSide,
	})
	downloads := downloadwire.New(assembly.NewDownloadUses(fetch, p.vaults, p.state, blobseal.GetReceivedBytes))
	hub := shareinvite.NewHub()
	invites := shareinvite.Deps{
		Relay: cloud.NewRelay(address, newHTTPClient()), Health: p.getHealth(), Clock: p.clock, Identity: p.identity, Device: device.Host{},
		Sharing: sharewire.NewFolderSharer(assembly.NewSharerUses(deps)), Receiving: sharewire.NewInvitationReceiver(assembly.NewReceiverUses(deps)),
		Random: deps.Random, Server: address, IsSameAddress: cloud.IsSameAddress, Hub: hub,
	}
	backend := NewBackend(deps).
		WithInvites(invitewire.New(
			invitewire.NewLinks(assembly.NewLinkUses(invites)), invitewire.NewRequests(assembly.NewRequestUses(invites)), invitewire.NewJoins(assembly.NewJoinUses(invites)),
		)).
		WithDeletions(p.state, assembly.NewResolveDeletions(wired)).
		WithTransfers(p.state, p.state).
		WithDownloads(downloads).
		WithAccountData(accountdata.Deps{Identity: p.identity, Challenges: serverSide, Account: cloudSide, Deletion: keep})
	life := lifecycle.NewLifecycle(lifecycle.Deps{
		Pass: pass, Loop: loop, Stream: idleStream{}, Host: p.vaults, State: p.state, Clock: p.clock, IsUnreachable: cloud.IsUnreachable,
	})
	backend.SetLifecycle(life)
	loopsOf := map[string]func(context.Context) error{
		"sign-in": keep.Execute, "restore": watch.Execute,
		"link": p.newLinkCourier(address).Execute,
		"chain": chaincourier.NewLoop(chaincourier.Deps{
			Identity: p.identity, Core: p.client, Chain: cloudSide, Health: p.getHealth(), Clock: p.clock, Sightings: p.state,
			Endorse: endorse.NewEndorse(endorse.Deps{Identity: p.identity, Host: p.vaults, State: p.state, Revisions: revisions, Format: wired.RevisionFormat}),
			Boundaries: revokebounds.NewReadBoundaries(revokebounds.Deps{
				Catalog: catalogSide, CatalogFormat: cloud.CatalogFormat{}, Shares: deps.Shares, ShareFormat: cloud.ShareFormat{}, Identity: p.identity, Chain: cloudSide,
			}),
		}, p.clock).Execute,
		"share-invite": shareinvite.NewCourier(hub).Execute,
		"downloads":    func(ctx context.Context) error { <-ctx.Done(); downloads.Close(); return ctx.Err() },
		"lifecycle":    func(ctx context.Context) error { <-ctx.Done(); return errors.Join(ctx.Err(), life.Close()) },
		"rotate":       rotatevaultkeys.NewLoop(rotatevaultkeys.LoopDeps{Deps: rotateDeps(deps), Health: p.getHealth()}, p.clock).Execute,
		"sync":         loop.Execute,
		"watch":        push.Execute,
	}
	return backend, loopsOf
}

func (p parts) newLinkCourier(address string) *linkcourier.Courier {
	return linkcourier.NewCourier(linkcourier.Deps{
		Core: p.client, Relay: cloud.NewRelay(address, newHTTPClient()),
		Health: p.getHealth(), Clock: p.clock, Server: address, IsSameAddress: cloud.IsSameAddress,
	})
}

func rotateDeps(deps syncvault.Deps) rotatevaultkeys.Deps {
	return rotatevaultkeys.Deps{
		Catalog: deps.CatalogAccess, Format: deps.CatalogFormat, Chain: deps.Chain, Crypto: deps.Crypto, Identity: deps.Identity, Host: deps.Host, State: deps.State, Random: deps.Random,
	}
}

func (p parts) getHealth() ports.Health { return besthealth.New(p.health, logging.Warn) }

func (p parts) withServer(address string) parts {
	p.state = p.state.WithServer(address)
	return p
}
