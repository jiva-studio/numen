package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/datawire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/downloadwire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/identitywire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/invitewire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/lifecyclewire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/sharewire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/subscriptionwire"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/vaultwire"
)

func mountMethods(service *server.API, r *runtime) {
	mountVaultMethods(service, r)
	mountSubscriptionMethods(service, r)
	if assembly.IsSharingBuilt {
		mountShareMethods(service, r)
		mountInviteMethods(service, r)
	}
	mountDownloadMethods(service, r)
	data := func(b *Backend) *datawire.Data { return b.Data }
	mountCall(service, r, api.MethodListSyncedData, data, (*datawire.Data).ListSyncedData)
	mountCall(service, r, api.MethodSetSyncedData, data, (*datawire.Data).SetSyncedData)
	life := func(b *Backend) *lifecyclewire.Lifecycle { return b.Lifecycle }
	mountCall(service, r, api.MethodSuspend, life, (*lifecyclewire.Lifecycle).Suspend)
	mountCall(service, r, api.MethodResume, life, (*lifecyclewire.Lifecycle).Resume)
}

func mountCall[G, Q, R any](service *server.API, r *runtime, method string, group func(*Backend) G, call func(G, context.Context, Q) (R, error)) {
	server.Handle(service, method, func(ctx context.Context, request Q) (R, error) {
		asked := ports.WithFreshReads(ctx)
		return handle(asked, r, method, func(b *Backend) (R, error) { return call(group(b), asked, request) })
	})
}

func handle[T any](ctx context.Context, r *runtime, operation string, call func(b *Backend) (T, error)) (T, error) {
	backend, err := r.getBackend()
	if err == nil {
		var result T
		if result, err = call(backend); err == nil {
			return result, nil
		}
	}
	var none T
	return none, r.failures.Describe(ctx, operation, err)
}

func mountVaultMethods(service *server.API, r *runtime) {
	vaults := func(b *Backend) *vaultwire.Vaults { return b.Vaults }
	mountCall(service, r, api.MethodListVaults, vaults, (*vaultwire.Vaults).ListVaults)
	mountCall(service, r, api.MethodListRemoteVaults, vaults, (*vaultwire.Vaults).ListRemoteVaults)
	mountCall(service, r, api.MethodConnectVault, vaults, (*vaultwire.Vaults).ConnectVault)
	mountCall(service, r, api.MethodStopSyncingVault, vaults, (*vaultwire.Vaults).StopSyncingVault)
	mountCall(service, r, api.MethodDeleteCloudVault, vaults, (*vaultwire.Vaults).DeleteCloudVault)
	mountCall(service, r, api.MethodPreviewConnect, vaults, (*vaultwire.Vaults).GetConnectPreview)
	mountCall(service, r, api.MethodGetStatus, vaults, (*vaultwire.Vaults).GetStatus)
	server.Stream(service, api.MethodWatchStatus, func(ctx context.Context, _ api.WatchStatusRequest, send func(api.StatusChange) error) error {
		read := func(b *Backend) (api.StatusChange, error) { return b.Vaults.ReadStatusChange(ctx) }
		return vaultwire.WatchStatus(ctx, r.parts.clock, func() (api.StatusChange, error) { return handle(ctx, r, api.MethodWatchStatus, read) }, send)
	})
	mountCall(service, r, api.MethodResolveDeletions, vaults, (*vaultwire.Vaults).ResolveDeletions)
}

func mountSubscriptionMethods(service *server.API, r *runtime) {
	subscription := func(b *Backend) *subscriptionwire.Subscription { return b.Subscription }
	mountCall(service, r, api.MethodGetSubscription, subscription, (*subscriptionwire.Subscription).GetSubscription)
	identity := func(b *Backend) *identitywire.Identity { return b.Identity }
	mountCall(service, r, api.MethodGetOrCreateIdentity, identity, (*identitywire.Identity).GetOrCreateIdentity)
}

func mountShareMethods(service *server.API, r *runtime) {
	shares := func(b *Backend) *sharewire.Shares { return b.Shares }
	mountCall(service, r, api.MethodGetShare, shares, (*sharewire.Shares).GetShare)
	mountCall(service, r, api.MethodListShares, shares, (*sharewire.Shares).ListShares)
	mountCall(service, r, api.MethodRemoveReader, shares, (*sharewire.Shares).RemoveReader)
	mountCall(service, r, api.MethodStopShare, shares, (*sharewire.Shares).StopShare)
	received := func(b *Backend) *sharewire.ReceivedShares { return b.ReceivedShares }
	mountCall(service, r, api.MethodListReceived, received, (*sharewire.ReceivedShares).ListReceived)
	mountCall(service, r, api.MethodLeaveShare, received, (*sharewire.ReceivedShares).LeaveShare)
}

func mountInviteMethods(service *server.API, r *runtime) {
	invites := func(b *Backend) *invitewire.Invites { return b.Invites }
	mountCall(service, r, api.MethodStartShareInvitation, invites, (*invitewire.Invites).StartShareInvitation)
	mountCall(service, r, api.MethodListShareInvitations, invites, (*invitewire.Invites).ListShareInvitations)
	mountCall(service, r, api.MethodRevokeShareInvitation, invites, (*invitewire.Invites).RevokeShareInvitation)
	mountCall(service, r, api.MethodListShareRequests, invites, (*invitewire.Invites).ListShareRequests)
	mountCall(service, r, api.MethodApproveShareRequest, invites, (*invitewire.Invites).ApproveShareRequest)
	mountCall(service, r, api.MethodDeclineShareRequest, invites, (*invitewire.Invites).DeclineShareRequest)
	mountCall(service, r, api.MethodPreviewShareInvitation, invites, (*invitewire.Invites).GetShareInvitationPreview)
	mountCall(service, r, api.MethodAcceptShareInvitation, invites, (*invitewire.Invites).AcceptShareInvitation)
	mountCall(service, r, api.MethodGetShareInvitationStatus, invites, (*invitewire.Invites).GetShareInvitationStatus)
}

func mountDownloadMethods(service *server.API, r *runtime) {
	downloads := func(b *Backend) *downloadwire.Downloads { return b.Downloads }
	mountCall(service, r, api.MethodFetchFile, downloads, (*downloadwire.Downloads).FetchFile)
	mountCall(service, r, api.MethodDropDownload, downloads, (*downloadwire.Downloads).DropDownload)
	mountCall(service, r, api.MethodGetDownloads, downloads, (*downloadwire.Downloads).GetDownloads)
}
