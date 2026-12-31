package core_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chathistory"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/embedding"
)

const articleChatID = "00000000-0000-4000-8000-000000000001"

func saveArticleTurn(t *testing.T, p *phone, start chatapi.BeginTurnRequest, answer string) {
	t.Helper()
	service := "/" + p.core.GetServiceName("chatHistory") + "/"
	if receipt := p.ask(t, service+chatapi.MethodBeginTurn, start); receipt["isStarted"] != true {
		t.Fatalf("BeginTurn returned %v, want a new turn", receipt)
	}
	p.ask(t, service+chatapi.MethodFinishTurn, chatapi.OutputRequest{
		VaultID: start.VaultID, ChatID: start.ChatID, RunID: start.RunID, Sequence: 1, Text: answer,
		Status: "completed", Agent: start.Agent, Model: start.Model,
	})
}

func findArticleMessages(ctx context.Context, t *testing.T, clients phoneClients, query string, mode v1.SearchMode) []*v1.SearchResult {
	t.Helper()
	answer, err := clients.search.SearchText(ctx, connect.NewRequest(&v1.SearchTextRequest{
		Query: query, Mode: mode, Kinds: []string{"plugin"},
		CollectionFilter: &v1.CollectionFilter{PluginId: chathistory.PluginID, Collection: chathistory.Collection},
	}))
	if err != nil {
		t.Fatal(err)
	}
	return answer.Msg.GetResults()
}

func TestThePhoneFindsTheNewArticlePassageAfterRestart(t *testing.T) {
	const phrase = "silver reeds"
	const paraphrase = "pale marsh vegetation"
	const passage = "At dawn the heron circles the lake, then settles beside the silver reeds along the far shore."
	stand := startComputeStandIn(t)
	model := embedding.GetComputeModel()
	stand.compute.SetModel(model.Name, model.Dimensions)
	stand.compute.SetVectorizer(func(text string, width int) []float32 {
		vector := make([]float32, width)
		if strings.Contains(text, phrase) || strings.Contains(text, paraphrase) {
			vector[0] = 1
		} else {
			vector[1] = 1
		}
		return vector
	})
	first, _ := startPhoneOnCompute(t, stand)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	start := chatapi.BeginTurnRequest{
		VaultID: getOpenVaultID(t, first), ChatID: articleChatID, RunID: "00000000-0000-4000-8000-000000000002",
		QuestionID: "00000000-0000-4000-8000-000000000003", AnswerID: "00000000-0000-4000-8000-000000000004",
		Text: "Article draft", Agent: "numen", Model: "local",
	}
	saveArticleTurn(t, first, start, "Opening paragraph")
	if err := first.core.Stop(); err != nil {
		t.Fatal(err)
	}
	p := startPhone(t, first.dir, first.keys)
	clients := newPhoneClients(p)
	service := "/" + p.core.GetServiceName("chatHistory") + "/"
	query := chatapi.GetMessagesRequest{VaultID: start.VaultID, ChatID: start.ChatID}
	page := p.ask(t, service+chatapi.MethodGetMessages, query)
	messages := asList(t, page["messages"])
	if len(messages) != 2 || asMap(t, messages[1])["messageId"] != start.AnswerID {
		t.Fatalf("after restart the draft holds %v", messages)
	}
	start.ParentID = start.AnswerID
	start.RunID = "00000000-0000-4000-8000-000000000005"
	start.QuestionID = "00000000-0000-4000-8000-000000000006"
	start.AnswerID = "00000000-0000-4000-8000-000000000007"
	start.Text = "Add the detail about the shore."
	saveArticleTurn(t, p, start, passage)
	turnSemanticSearchOn(ctx, t, clients, findSearchPlugin(ctx, t, clients).GetId(), findComputeRow(ctx, t, clients))
	isPassage := func(result *v1.SearchResult) bool {
		target := result.GetTarget()
		return target.GetGroupId() == start.ChatID && target.GetSourceId() == start.AnswerID
	}
	waitFor(ctx, t, "the new passage by its words", func() bool {
		return slices.ContainsFunc(findArticleMessages(ctx, t, clients, phrase, v1.SearchMode_SEARCH_MODE_WORDS), isPassage)
	})
	waitFor(ctx, t, "the new passage by its meaning", func() bool {
		results := findArticleMessages(ctx, t, clients, paraphrase, v1.SearchMode_SEARCH_MODE_MEANING)
		return len(results) > 0 && isPassage(results[0])
	})
	query.MessageID = start.AnswerID
	page = p.ask(t, service+chatapi.MethodGetMessages, query)
	if !slices.ContainsFunc(asList(t, page["messages"]), func(entry any) bool {
		message := asMap(t, entry)
		return message["messageId"] == query.MessageID && message["text"] == passage
	}) {
		t.Fatalf("the message target opened %v", page)
	}
	writeSearchSettings(ctx, t, clients, chathistory.PluginID, map[string]any{"searchEnabled": false})
	waitFor(ctx, t, "the passage withdrawn from search", func() bool {
		return len(findArticleMessages(ctx, t, clients, phrase, v1.SearchMode_SEARCH_MODE_WORDS)) == 0
	})
	if page := p.ask(t, service+chatapi.MethodGetMessages, query); len(asList(t, page["messages"])) == 0 {
		t.Fatal("the direct message link stopped working when search was turned off")
	}
}
