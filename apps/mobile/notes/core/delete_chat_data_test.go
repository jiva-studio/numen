package core_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
)

func deleteChatData(t *testing.T, phone *phone, vaultID string) int {
	t.Helper()
	path := numenv1connect.PluginDataServiceDeletePluginDataProcedure
	url := fmt.Sprintf("http://127.0.0.1:%d%s", phone.port, path)
	body := strings.NewReader(fmt.Sprintf(`{"pluginId":%q}`, chatapi.Service))
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+phone.core.Token())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("Numen-Vault", vaultID)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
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
	if got := deleteChatData(t, p, "another"); got != http.StatusPreconditionFailed {
		t.Fatalf("another vault: %d", got)
	}
	query := map[string]any{"vaultId": vaultID}
	if list := p.ask(t, service+chatapi.MethodListChats, query); len(asList(t, list["chats"])) != 1 {
		t.Fatalf("history after rejected delete: %v", list)
	}
	if got := deleteChatData(t, p, vaultID); got != http.StatusOK {
		t.Fatalf("delete: %d", got)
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
