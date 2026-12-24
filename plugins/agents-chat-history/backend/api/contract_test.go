package api_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/plugintest"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
)

func TestHistoryContracts(t *testing.T) {
	const fixtures = "../../testdata/api"
	contracts := map[string]plugintest.MessageContract{
		api.MethodBeginTurn:        {CreateRequest: func() any { return &api.BeginTurnRequest{} }, CreateResponse: func() any { return &api.BeginTurnResponse{} }},
		api.MethodAppendOutput:     {CreateRequest: func() any { return &api.OutputRequest{} }, CreateResponse: func() any { return &struct{}{} }},
		api.MethodFinishTurn:       {CreateRequest: func() any { return &api.OutputRequest{} }, CreateResponse: func() any { return &struct{}{} }},
		api.MethodListChats:        {CreateRequest: func() any { return &api.ListChatsRequest{} }, CreateResponse: func() any { return &api.ListChatsResponse{} }},
		api.MethodSearchChats:      {CreateRequest: func() any { return &api.SearchChatsRequest{} }, CreateResponse: func() any { return &api.SearchChatsResponse{} }},
		api.MethodGetMessages:      {CreateRequest: func() any { return &api.GetMessagesRequest{} }, CreateResponse: func() any { return &api.GetMessagesResponse{} }},
		api.MethodRenameChat:       {CreateRequest: func() any { return &api.RenameChatRequest{} }, CreateResponse: func() any { return &struct{}{} }},
		api.MethodDeleteChat:       {CreateRequest: func() any { return &api.DeleteChatRequest{} }, CreateResponse: func() any { return &struct{}{} }},
		api.MethodWatchChanges:     {CreateRequest: func() any { return &api.WatchChangesRequest{} }, CreateResponse: func() any { return &api.Change{} }},
		api.MethodGetRetention:     {CreateRequest: func() any { return &struct{}{} }, CreateResponse: func() any { return &api.RetentionSetting{} }},
		api.MethodPreviewRetention: {CreateRequest: func() any { return &api.RetentionSetting{} }, CreateResponse: func() any { return &api.PreviewRetentionResponse{} }},
		api.MethodConfirmRetention: {CreateRequest: func() any { return &api.ConfirmRetentionRequest{} }, CreateResponse: func() any { return &api.RetentionSetting{} }},
		api.MethodRefreshRetention: {CreateRequest: func() any { return &struct{}{} }, CreateResponse: func() any { return &struct{}{} }},
	}
	plugintest.CheckFixturePairs(t, fixtures, contracts)
	plugintest.CheckMessageFixtures(t, fixtures, contracts)
}
