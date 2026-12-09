package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/accountwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/downloadwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/invitewire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/lifecyclewire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/sharewire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/subscriptionwire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/vaultwire"
)

func mountMethods(service *server.API, r *runtime) {
	mountVaultMethods(service, r)
	mountSubscriptionMethods(service, r)
	mountAccountMethods(service, r)
	if assembly.IsSharingBuilt {
		mountShareMethods(service, r)
		mountInviteMethods(service, r)
	}
	mountDownloadMethods(service, r)
	life := func(b *Backend) *lifecyclewire.Lifecycle { return b.Lifecycle }
	mountCall(service, r, api.MethodSuspend, life, (*lifecyclewire.Lifecycle).Suspend)
	mountCall(service, r, api.MethodResume, life, (*lifecyclewire.Lifecycle).Resume)
}

func mountCall[G, Q, R any](service *server.API, r *runtime, method string, group func(*Backend) G, call func(G, context.Context, Q) (R, error)) {
	server.Handle(service, method, func(ctx context.Context, request Q) (R, error) {
		return handle(ctx, r, method, func(b *Backend) (R, error) { return call(group(b), ctx, request) })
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
	code, text := r.failures.Describe(ctx, operation, err)
	return none, server.NewAPIError(code, text)
}

func mountVaultMethods(service *server.API, r *runtime) {
	vaults := func(b *Backend) *vaultwire.Vaults { return b.Vaults }
	mountCall(service, r, api.MethodListVaults, vaults, (*vaultwire.Vaults).ListVaults)
	mountCall(service, r, api.MethodListRemoteVaults, vaults, (*vaultwire.Vaults).ListRemoteVaults)
	server.Handle(service, api.MethodConnectVault, func(ctx context.Context, request api.ConnectVaultRequest) (api.ConnectVaultResponse, error) {
		return handle(ctx, r, api.MethodConnectVault, func(b *Backend) (api.ConnectVaultResponse, error) {
			response, err := b.Vaults.ConnectVault(ctx, request)
			if err == nil {
				r.wakes.PassVault(domain.VaultID(request.VaultID))
			}
			return response, err
		})
	})
	mountCall(service, r, api.MethodStopSyncingVault, vaults, (*vaultwire.Vaults).StopSyncingVault)
	mountCall(service, r, api.MethodDeleteCloudVault, vaults, (*vaultwire.Vaults).DeleteCloudVault)
	mountCall(service, r, api.MethodPreviewConnect, vaults, (*vaultwire.Vaults).GetConnectPreview)
	mountCall(service, r, api.MethodGetStatus, vaults, (*vaultwire.Vaults).GetStatus)
	server.Handle(service, api.MethodResolveDeletions, func(ctx context.Context, request api.ResolveDeletionsRequest) (api.ResolveDeletionsResponse, error) {
		return handle(ctx, r, api.MethodResolveDeletions, func(b *Backend) (api.ResolveDeletionsResponse, error) { return r.resolveDeletions(ctx, b, request) })
	})
}

func mountSubscriptionMethods(service *server.API, r *runtime) {
	subscription := func(b *Backend) *subscriptionwire.Subscription { return b.Subscription }
	mountCall(service, r, api.MethodGetSubscription, subscription, (*subscriptionwire.Subscription).GetSubscription)
	mountCall(service, r, api.MethodListPlans, subscription, (*subscriptionwire.Subscription).ListPlans)
	mountCall(service, r, api.MethodChangePlan, subscription, (*subscriptionwire.Subscription).ChangePlan)
	mountCall(service, r, api.MethodLinkSubscription, subscription, (*subscriptionwire.Subscription).LinkSubscription)
	mountCall(service, r, api.MethodUnlinkSubscription, subscription, (*subscriptionwire.Subscription).UnlinkSubscription)
	payments := func(b *Backend) *subscriptionwire.Payments { return b.Payments }
	mountCall(service, r, api.MethodCreateCheckout, payments, (*subscriptionwire.Payments).CreateCheckout)
	mountCall(service, r, api.MethodCreatePortalSession, payments, (*subscriptionwire.Payments).CreatePortalSession)
}

func mountAccountMethods(service *server.API, r *runtime) {
	account := func(b *Backend) *accountwire.Account { return b.Account }
	mountCall(service, r, api.MethodGetAccountState, account, (*accountwire.Account).GetAccountState)
	mountCall(service, r, api.MethodDeleteCloudData, account, (*accountwire.Account).DeleteCloudData)
	mountCall(service, r, api.MethodExportAccountData, account, (*accountwire.Account).ExportAccountData)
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

// resolveDeletions takes the answer and asks the loop for a pass over the vault, which neither a file nor the server
// names while the paused removals wait.
func (r *runtime) resolveDeletions(ctx context.Context, b *Backend, request api.ResolveDeletionsRequest) (api.ResolveDeletionsResponse, error) {
	response, err := b.Vaults.ResolveDeletions(ctx, request)
	if err == nil {
		r.wakes.PassVault(domain.VaultID(request.VaultID))
	}
	return response, err
}
