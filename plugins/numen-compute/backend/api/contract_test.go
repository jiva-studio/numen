package api_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/plugintest"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
)

const fixtureDir = "../../testdata/api"

func getContracts() map[string]plugintest.MessageContract {
	return map[string]plugintest.MessageContract{
		api.MethodGetPermission: {CreateRequest: func() any { return &api.GetPermissionRequest{} }, CreateResponse: func() any { return &api.GetPermissionResponse{} }},
		api.MethodSetPermission: {CreateRequest: func() any { return &api.SetPermissionRequest{} }, CreateResponse: func() any { return &api.SetPermissionResponse{} }},
		api.MethodGetUsage:      {CreateRequest: func() any { return &api.GetUsageRequest{} }, CreateResponse: func() any { return &api.GetUsageResponse{} }},
	}
}

func TestMessagesMatchFixtures(t *testing.T) {
	plugintest.CheckMessageFixtures(t, fixtureDir, getContracts())
}

func TestEveryMethodHasItsFixturePair(t *testing.T) {
	plugintest.CheckFixturePairs(t, fixtureDir, getContracts())
}
