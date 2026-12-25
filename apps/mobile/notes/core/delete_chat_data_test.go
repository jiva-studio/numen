package core_test

import (
	"net/http"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
)

func deleteChatData(t *testing.T, phone *phone, vaultID string) error {
	t.Helper()
	client, address := newPhoneClient(phone)
	data := numenv1connect.NewPluginDataServiceClient(client, address, connect.WithProtoJSON())
	req := connect.NewRequest(&v1.DeletePluginDataRequest{PluginId: chatapi.Service})
	req.Header().Set("Numen-Vault", vaultID)
	_, err := data.DeletePluginData(t.Context(), req)
	return err
}

func TestDeleteChatDataChecksTheVaultAndFencesLateReplies(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	vaultID := getOpenVaultID(t, p)
	service := "/" + p.core.GetServiceName("chatHistory") + "/"
	start := chatapi.BeginTurnRequest{
		VaultID: vaultID, ChatID: "00000000-0000-4000-8000-000000000001", RunID: "00000000-0000-4000-8000-000000000002",
		QuestionID: "00000000-0000-4000-8000-000000000003", AnswerID: "00000000-0000-4000-8000-000000000004",
		ParentID: "", Text: "Article draft", Agent: "numen", Model: "local",
	}
	p.ask(t, service+chatapi.MethodBeginTurn, start)
	if err := deleteChatData(t, p, "another"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("another vault: %v", err)
	}
	query := map[string]any{"vaultId": vaultID}
	if list := p.ask(t, service+chatapi.MethodListChats, query); len(asList(t, list["chats"])) != 1 {
		t.Fatalf("history after rejected delete: %v", list)
	}
	if err := deleteChatData(t, p, vaultID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if list := p.ask(t, service+chatapi.MethodListChats, query); len(asList(t, list["chats"])) != 0 {
		t.Fatalf("history after delete: %v", list)
	}
	if got, _ := p.send(t, service+chatapi.MethodFinishTurn, chatapi.OutputRequest{
		VaultID: vaultID, ChatID: start.ChatID, RunID: start.RunID, Sequence: 1, Text: "late",
		Status: "completed", Error: "", Agent: start.Agent, Model: start.Model,
	}, true); got != http.StatusNotFound {
		t.Fatalf("late reply: %d", got)
	}
}
