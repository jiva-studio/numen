package core_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
)

func TestThePhoneReadsChatHistoryAfterRestartWithoutAnIdentity(t *testing.T) {
	dir := t.TempDir()
	keys := newMemoryKeyVault()
	first := startPhone(t, dir, keys)
	vaultID := getOpenVaultID(t, first)
	service := "/" + first.core.GetServiceName("chatHistory") + "/"
	const chatID = "00000000-0000-4000-8000-000000000001"
	start := chatapi.BeginTurnRequest{
		VaultID: vaultID, ChatID: chatID, RunID: "00000000-0000-4000-8000-000000000002",
		QuestionID: "00000000-0000-4000-8000-000000000003", AnswerID: "00000000-0000-4000-8000-000000000004",
		ParentID: "", Text: "Article draft", Agent: "numen", Model: "local",
	}
	if receipt := first.ask(t, service+chatapi.MethodBeginTurn, start); receipt["isStarted"] != true {
		t.Fatalf("BeginTurn returned %v, want a new turn", receipt)
	}
	first.ask(t, service+chatapi.MethodFinishTurn, chatapi.OutputRequest{
		VaultID: vaultID, ChatID: chatID, RunID: start.RunID, Sequence: 1, Text: "Opening paragraph",
		Status: "completed", Error: "", Agent: start.Agent, Model: start.Model,
	})
	if err := first.core.Stop(); err != nil {
		t.Fatal(err)
	}

	again := startPhone(t, dir, keys)
	list := again.ask(t, service+chatapi.MethodListChats, map[string]any{"vaultId": vaultID})
	chats := asList(t, list["chats"])
	if len(chats) != 1 || asMap(t, chats[0])["title"] != start.Text {
		t.Fatalf("after restart ListChats returned %v, want one chat titled %q", chats, start.Text)
	}
	page := again.ask(t, service+chatapi.MethodGetMessages, map[string]any{"vaultId": vaultID, "chatId": chatID})
	messages := asList(t, page["messages"])
	if len(messages) != 2 || asMap(t, messages[1])["text"] != "Opening paragraph" {
		t.Fatalf("after restart GetMessages returned %v, want the question and its answer", messages)
	}
}

func TestThePhoneRejectsChatRequestsOutsideTheOpenVault(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	path := "/" + p.core.GetServiceName("chatHistory") + "/" + chatapi.MethodListChats
	query := map[string]any{"vaultId": getOpenVaultID(t, p)}
	if status, _ := p.send(t, path, query, false); status != http.StatusUnauthorized {
		t.Fatalf("ListChats without a token returned %d, want 401", status)
	}
	other := createPhoneVault(t, p.core, p.dir, "Garden")
	query["vaultId"] = other
	if status, _ := p.send(t, path, query, true); status != http.StatusPreconditionFailed {
		t.Fatalf("ListChats for another vault returned %d, want 412", status)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d%s", p.port, path)
	body := strings.NewReader(fmt.Sprintf(`{"vaultId":%q}`, other))
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+p.core.Token())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Numen-Vault", other)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusPreconditionFailed {
		t.Fatalf("ListChats with a supplied vault header returned %d, want 412", res.StatusCode)
	}
}
