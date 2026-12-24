package service

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

const (
	firstChatID  = "00000000-0000-4000-8000-000000000001"
	secondChatID = "00000000-0000-4000-8000-000000000002"
)

func createChatTools(t *testing.T) (*tools.Registry, *histories, *clocktest.Fake, *int) {
	t.Helper()
	clock := &clocktest.Fake{}
	clock.Set(time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC))
	opened := 0
	vaults := archive.NewVaults(func(id string) ports.Records {
		opened++
		return records.New(hosttest.New(id).Store())
	}, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	h := &histories{vaults: vaults}
	registry := tools.New()
	if err := h.registerTools(registry); err != nil {
		t.Fatal(err)
	}
	return registry, h, clock, &opened
}

func createChat(t *testing.T, h *histories, vaultID domain.VaultID, id string) {
	t.Helper()
	chat := h.vaults.GetArchive(string(vaultID))
	ref := conversation.Reference{
		QuestionID: "00000000-0000-4000-8000-000000000003",
		AnswerID:   "00000000-0000-4000-8000-000000000004",
		RunID:      "00000000-0000-4000-8000-000000000005",
	}
	if _, err := chat.BeginTurn(t.Context(), archive.Start{ChatID: id, Reference: ref, Text: "Wolves\nprivate draft"}); err != nil {
		t.Fatal(err)
	}
	if err := chat.FinishTurn(t.Context(), archive.Output{
		ChatID: id, RunID: ref.RunID, Sequence: 1, Text: "private reply", Status: conversation.Completed,
	}); err != nil {
		t.Fatal(err)
	}
}

func invokeChatList(t *testing.T, registry *tools.Registry, vault, arguments string) *tools.CallResult {
	t.Helper()
	result, err := registry.InvokeTool(t.Context(), tools.Call{
		Name: "chat_list", VaultID: vault, Arguments: []byte(arguments),
	})
	if err != nil || result.GetResult() == nil {
		t.Fatalf("chat_list: %v, %v", result, err)
	}
	return result.GetResult()
}

func readChatList(t *testing.T, registry *tools.Registry, vault, arguments string) chatListOutput {
	t.Helper()
	result := invokeChatList(t, registry, vault, arguments)
	if result.GetIsError() || strings.Contains(string(result.GetStructured()), "private") {
		t.Fatalf("chat_list: %v", result)
	}
	var page chatListOutput
	if err := json.Unmarshal(result.GetStructured(), &page); err != nil {
		t.Fatal(err)
	}
	return page
}

func TestChatListRequiresReadPermissionAndVault(t *testing.T) {
	registry, _, _, opened := createChatTools(t)
	list, err := registry.ListTools(t.Context())
	if err != nil || len(list.Tools) != 1 {
		t.Fatalf("tools: %v, %v", list, err)
	}
	tool := list.Tools[0]
	if tool.GetName() != "chat_list" || tool.GetEffect() != tools.ReadOnly || !slices.Equal(tool.GetRequires(), []string{"chat:read"}) {
		t.Fatalf("tool: %v", tool)
	}
	if !invokeChatList(t, registry, "", "{}").GetIsError() || *opened != 0 {
		t.Fatal("a call without a vault must fail before opening a store")
	}
}

func TestChatListRejectsInvalidArguments(t *testing.T) {
	registry, _, _, _ := createChatTools(t)
	for _, input := range []string{
		`{"vaultId":"other"}`, `{"sort":"title"}`, `{"order":"down"}`,
		`{"limit":0}`, `{"limit":-1}`, `{"limit":101}`, `{"cursor":"broken"}`,
	} {
		if !invokeChatList(t, registry, "writing", input).GetIsError() {
			t.Errorf("accepted %s", input)
		}
	}
}

func TestChatListKeepsLinksAfterRename(t *testing.T) {
	registry, h, _, _ := createChatTools(t)
	createChat(t, h, "writing", firstChatID)
	page := readChatList(t, registry, "writing", "{}")
	if len(page.Chats) != 1 || page.Chats[0].Title != "Wolves" || page.Chats[0].Link != "numen://chat/"+firstChatID {
		t.Fatalf("first page: %+v", page)
	}
	if err := h.vaults.GetArchive("writing").Rename(t.Context(), firstChatID, "Atlas"); err != nil {
		t.Fatal(err)
	}
	renamed := readChatList(t, registry, "writing", "{}")
	if len(renamed.Chats) != 1 || renamed.Chats[0].Title != "Atlas" || renamed.Chats[0].Link != page.Chats[0].Link {
		t.Fatalf("renamed: %+v", renamed)
	}
	if empty := readChatList(t, registry, "other", "{}"); empty.Chats == nil || len(empty.Chats) != 0 {
		t.Fatalf("other vault: %+v", empty)
	}
}

func TestChatListCursorUsesArchiveScope(t *testing.T) {
	registry, h, _, _ := createChatTools(t)
	for _, vault := range []domain.VaultID{"writing", "other"} {
		createChat(t, h, vault, firstChatID)
		createChat(t, h, vault, secondChatID)
	}
	page := readChatList(t, registry, "writing", `{"limit":1}`)
	if len(page.Chats) != 1 || page.Chats[0].ChatID != firstChatID || page.NextCursor == "" {
		t.Fatalf("first page: %+v", page)
	}
	input := `{"cursor":"` + page.NextCursor + `"}`
	next := readChatList(t, registry, "writing", input)
	if len(next.Chats) != 1 || next.Chats[0].ChatID != secondChatID || next.NextCursor != "" {
		t.Fatalf("next page: %+v", next)
	}
	if !invokeChatList(t, registry, "other", input).GetIsError() ||
		!invokeChatList(t, registry, "writing", `{"order":"asc","cursor":"`+page.NextCursor+`"}`).GetIsError() {
		t.Fatal("a cursor escaped its vault or order")
	}
}

func TestChatListSortsByMessageOrModification(t *testing.T) {
	registry, h, clock, _ := createChatTools(t)
	createChat(t, h, "writing", firstChatID)
	clock.Advance(time.Hour)
	createChat(t, h, "writing", secondChatID)
	clock.Advance(time.Hour)
	if err := h.vaults.GetArchive("writing").Rename(t.Context(), firstChatID, "Updated"); err != nil {
		t.Fatal(err)
	}
	byMessage := readChatList(t, registry, "writing", "{}")
	byChange := readChatList(t, registry, "writing", `{"sort":"lastModifiedAt"}`)
	ascending := readChatList(t, registry, "writing", `{"order":"asc"}`)
	if len(byMessage.Chats) != 2 || len(byChange.Chats) != 2 || len(ascending.Chats) != 2 ||
		byMessage.Chats[0].ChatID != secondChatID || byChange.Chats[0].ChatID != firstChatID ||
		ascending.Chats[0].ChatID != firstChatID {
		t.Fatalf("message: %+v, change: %+v, ascending: %+v", byMessage, byChange, ascending)
	}
}
