package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/accountwire"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/backupwire"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/errorwire"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/feedbackwire"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/subscriptionwire"
)

func mountMethods(service *server.API, r *runtime) {
	subscription := func(b *Backend) *subscriptionwire.Subscription { return b.Subscription }
	mountCall(service, r, api.MethodGetSubscription, subscription, (*subscriptionwire.Subscription).GetSubscription)
	mountCall(service, r, api.MethodListPlans, subscription, (*subscriptionwire.Subscription).ListPlans)
	mountCall(service, r, api.MethodChangePlan, subscription, (*subscriptionwire.Subscription).ChangePlan)
	mountCall(service, r, api.MethodLinkSubscription, subscription, (*subscriptionwire.Subscription).LinkSubscription)
	mountCall(service, r, api.MethodUnlinkSubscription, subscription, (*subscriptionwire.Subscription).UnlinkSubscription)
	payments := func(b *Backend) *subscriptionwire.Payments { return b.Payments }
	mountCall(service, r, api.MethodCreateCheckout, payments, (*subscriptionwire.Payments).CreateCheckout)
	mountCall(service, r, api.MethodCreatePortalSession, payments, (*subscriptionwire.Payments).CreatePortalSession)
	mountCall(service, r, api.MethodResumeSubscription, payments, (*subscriptionwire.Payments).ResumeSubscription)
	purchases := func(b *Backend) *subscriptionwire.StorePurchases { return b.StorePurchases }
	mountCall(service, r, api.MethodPrepareStorePurchase, purchases, (*subscriptionwire.StorePurchases).PrepareStorePurchase)
	mountCall(service, r, api.MethodReportStorePurchase, purchases, (*subscriptionwire.StorePurchases).ReportStorePurchase)
	mountCall(service, r, api.MethodRestoreStorePurchase, purchases, (*subscriptionwire.StorePurchases).RestoreStorePurchase)
	account := func(b *Backend) *accountwire.Account { return b.Account }
	mountCall(service, r, api.MethodGetAccountState, account, (*accountwire.Account).GetAccountState)
	mountCall(service, r, api.MethodGetOrCreateIdentity, account, (*accountwire.Account).GetOrCreateIdentity)
	mountCall(service, r, api.MethodDeleteCloudData, account, (*accountwire.Account).DeleteCloudData)
	mountCall(service, r, api.MethodExportAccountData, account, (*accountwire.Account).ExportAccountData)
	backup := func(b *Backend) *backupwire.Backup { return b.Backup }
	mountCall(service, r, api.MethodGetBackup, backup, (*backupwire.Backup).GetBackup)
	mountCall(service, r, api.MethodMarkBackedUp, backup, (*backupwire.Backup).MarkBackedUp)
}

// mountFeedback registers the method that needs neither the account server nor an identity.
func mountFeedback(service *server.API, failures *errorwire.Failures, feedback *feedbackwire.Feedback) {
	server.Handle(service, api.MethodSendFeedback, func(ctx context.Context, request api.SendFeedbackRequest) (api.SendFeedbackResponse, error) {
		answer, err := feedback.SendFeedback(ctx, request)
		if err != nil {
			return api.SendFeedbackResponse{}, failures.DescribeAs(ctx, api.MethodSendFeedback, err, "error.feedbackFailed")
		}
		return answer, nil
	})
}
