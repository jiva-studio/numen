package service

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

const (
	firstChatID  = "00000000-0000-4000-8000-000000000001"
	secondChatID = "00000000-0000-4000-8000-000000000002"
)

type chatTools struct {
	registry *tools.Registry
	history  *histories
	clock    *clocktest.Fake
	opened   int
}

func createChatTools(t *testing.T) *chatTools {
	t.Helper()
	clock := &clocktest.Fake{}
	clock.Set(time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC))
	fixture := &chatTools{clock: clock, registry: tools.New(), history: nil, opened: 0}
	vaults := archive.NewVaults(func(string) ports.Records {
		fixture.opened++
		return records.New(testsupport.NewFolder())
	}, clock)
	t.Cleanup(func() {
		if err := vaults.Close(); err != nil {
			t.Error(err)
		}
	})
	fixture.history = &histories{vaults: vaults, retention: deviceRetention{}}
	if err := fixture.history.registerTools(fixture.registry, server.New().Lifecycle()); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func createChat(t *testing.T, h *histories, vaultID domain.VaultID, id string) {
	t.Helper()
	chat := h.vaults.GetArchive(t.Context(), string(vaultID))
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
	fixture := createChatTools(t)
	registry := fixture.registry
	list, err := registry.ListTools(t.Context())
	if err != nil || len(list.Tools) != 1 {
		t.Fatalf("tools: %v, %v", list, err)
	}
	tool := list.Tools[0]
	if tool.GetName() != "chat_list" || tool.GetEffect() != tools.ReadOnly || !slices.Equal(tool.GetRequires(), []string{"vault:read"}) {
		t.Fatalf("tool: %v", tool)
	}
	if !invokeChatList(t, registry, "", "{}").GetIsError() || fixture.opened != 0 {
		t.Fatal("a call without a vault must fail before opening a store")
	}
}

func TestTheChatToolTextsFollowTheRules(t *testing.T) {
	toolstest.CheckTexts(t, createChatTools(t).registry)
}

func TestChatToolsFollowLiveSettings(t *testing.T) {
	fixture := createChatTools(t)
	config := server.New().Lifecycle()
	registry := tools.New()
	if err := fixture.history.registerTools(registry, config); err != nil {
		t.Fatal(err)
	}
	for _, setting := range []string{"false", "true"} {
		if _, err := config.ApplyConfig(t.Context(), map[string]string{"toolsEnabled": setting}); err != nil {
			t.Fatal(err)
		}
		list, err := registry.ListTools(t.Context())
		if err != nil || (len(list.Tools) == 1) != (setting == "true") {
			t.Fatalf("toolsEnabled=%s: %v, %v", setting, list, err)
		}
		if setting == "false" {
			result, err := registry.InvokeTool(t.Context(), tools.Call{Name: "chat_list", VaultID: "writing", Arguments: []byte("{}")})
			if err != nil || result.GetError() != tools.ErrorCodeUnknownTool || fixture.opened != 0 {
				t.Fatalf("disabled tool: %v, %v", result, err)
			}
		}
	}
}

func TestChatListRejectsInvalidArguments(t *testing.T) {
	registry := createChatTools(t).registry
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
	fixture := createChatTools(t)
	registry, h := fixture.registry, fixture.history
	createChat(t, h, "writing", firstChatID)
	page := readChatList(t, registry, "writing", "{}")
	if len(page.Chats) != 1 || page.Chats[0].Title != "Wolves" || page.Chats[0].Link != "numen://chat/"+firstChatID {
		t.Fatalf("first page: %+v", page)
	}
	if err := h.vaults.GetArchive(t.Context(), "writing").Rename(t.Context(), firstChatID, "Atlas"); err != nil {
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
	fixture := createChatTools(t)
	registry, h := fixture.registry, fixture.history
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
	fixture := createChatTools(t)
	registry, h, clock := fixture.registry, fixture.history, fixture.clock
	createChat(t, h, "writing", firstChatID)
	clock.Advance(time.Hour)
	createChat(t, h, "writing", secondChatID)
	clock.Advance(time.Hour)
	if err := h.vaults.GetArchive(t.Context(), "writing").Rename(t.Context(), firstChatID, "Updated"); err != nil {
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
