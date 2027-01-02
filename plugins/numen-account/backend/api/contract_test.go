package api_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/plugintest"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
)

const fixtureDir = "../../testdata/api"

func getContracts() map[string]plugintest.MessageContract {
	return map[string]plugintest.MessageContract{
		api.MethodGetSubscription: {
			CreateRequest: func() any { return &api.GetSubscriptionRequest{} }, CreateResponse: func() any { return &api.GetSubscriptionResponse{} },
		},
		api.MethodListPlans:        {CreateRequest: func() any { return &api.ListPlansRequest{} }, CreateResponse: func() any { return &api.ListPlansResponse{} }},
		api.MethodLinkSubscription: {CreateRequest: func() any { return &api.LinkSubscriptionRequest{} }, CreateResponse: func() any { return &api.LinkSubscriptionResponse{} }},
		api.MethodUnlinkSubscription: {
			CreateRequest: func() any { return &api.UnlinkSubscriptionRequest{} }, CreateResponse: func() any { return &api.UnlinkSubscriptionResponse{} },
		},
		api.MethodResumeSubscription: {
			CreateRequest: func() any { return &api.ResumeSubscriptionRequest{} }, CreateResponse: func() any { return &api.ResumeSubscriptionResponse{} },
		},
		api.MethodChangePlan: {CreateRequest: func() any { return &api.ChangePlanRequest{} }, CreateResponse: func() any { return &api.ChangePlanResponse{} }},
		api.MethodCreatePortalSession: {
			CreateRequest: func() any { return &api.CreatePortalSessionRequest{} }, CreateResponse: func() any { return &api.CreatePortalSessionResponse{} },
		},
		api.MethodCreateCheckout: {
			CreateRequest: func() any { return &api.CreateCheckoutRequest{} }, CreateResponse: func() any { return &api.CreateCheckoutResponse{} },
		},
		api.MethodPrepareStorePurchase: {
			CreateRequest: func() any { return &api.PrepareStorePurchaseRequest{} }, CreateResponse: func() any { return &api.PrepareStorePurchaseResponse{} },
		},
		api.MethodReportStorePurchase: {
			CreateRequest: func() any { return &api.ReportStorePurchaseRequest{} }, CreateResponse: func() any { return &api.ReportStorePurchaseResponse{} },
		},
		api.MethodRestoreStorePurchase: {
			CreateRequest: func() any { return &api.RestoreStorePurchaseRequest{} }, CreateResponse: func() any { return &api.RestoreStorePurchaseResponse{} },
		},
		api.MethodGetAccountState: {
			CreateRequest: func() any { return &api.GetAccountStateRequest{} }, CreateResponse: func() any { return &api.GetAccountStateResponse{} },
		},
		api.MethodDeleteCloudData: {
			CreateRequest: func() any { return &api.DeleteCloudDataRequest{} }, CreateResponse: func() any { return &api.DeleteCloudDataResponse{} },
		},
		api.MethodExportAccountData: {
			CreateRequest: func() any { return &api.ExportAccountDataRequest{} }, CreateResponse: func() any { return &api.ExportAccountDataResponse{} },
		},
		api.MethodGetBackup:    {CreateRequest: func() any { return &api.GetBackupRequest{} }, CreateResponse: func() any { return &api.GetBackupResponse{} }},
		api.MethodMarkBackedUp: {CreateRequest: func() any { return &api.MarkBackedUpRequest{} }, CreateResponse: func() any { return &api.MarkBackedUpResponse{} }},
		api.MethodGetOrCreateIdentity: {
			CreateRequest: func() any { return &api.GetOrCreateIdentityRequest{} }, CreateResponse: func() any { return &api.GetOrCreateIdentityResponse{} },
		},
		api.MethodSendFeedback: {
			CreateRequest: func() any { return &api.SendFeedbackRequest{} }, CreateResponse: func() any { return &api.SendFeedbackResponse{} },
		},
	}
}

func TestMessagesMatchFixtures(t *testing.T) {
	plugintest.CheckMessageFixtures(t, fixtureDir, getContracts())
}

func TestEveryMethodHasItsFixturePair(t *testing.T) {
	plugintest.CheckFixturePairs(t, fixtureDir, getContracts())
}
