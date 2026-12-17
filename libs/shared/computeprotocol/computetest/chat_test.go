package computetest_test

import (
	"net/http"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/computeprotocol/computetest"
	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1/computev1connect"
)

func readChat(t *testing.T, client computev1connect.ChatServiceClient, req *computev1.ChatRequest) ([]*computev1.ChatResponse, error) {
	t.Helper()
	stream, err := client.Chat(t.Context(), newRequest(req, token))
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := stream.Close(); err != nil {
			t.Errorf("close the stream: %v", err)
		}
	}()
	var responses []*computev1.ChatResponse
	for stream.Receive() {
		responses = append(responses, stream.Msg())
	}
	return responses, stream.Err()
}

func TestChatStreamsTheReplyThenTheFinishAndCountsTheTokens(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetChatReply(
		&computev1.ChatResponse{Event: &computev1.ChatResponse_TextDelta{TextDelta: "The vet "}},
		&computev1.ChatResponse{Event: &computev1.ChatResponse_TextDelta{TextDelta: "is on Friday."}},
	)
	client := computev1connect.NewChatServiceClient(http.DefaultClient, server.URL)

	responses, err := readChat(t, client, &computev1.ChatRequest{RequestId: "turn-1", Messages: []*computev1.ChatMessage{{Role: "user", Text: "When is the vet?"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}

	if len(responses) != 3 || responses[0].GetTextDelta() != "The vet " || responses[1].GetTextDelta() != "is on Friday." {
		t.Fatalf("responses = %v", responses)
	}
	finish := responses[2].GetFinish()
	if finish.GetReason() != computev1.FinishReason_FINISH_REASON_STOP || finish.GetUsedTokens() != 9 {
		t.Errorf("finish = %v, want stop with 9 tokens", finish)
	}
	if used := readUsage(t, server)[computev1.Metric_METRIC_CHAT_TOKENS].GetUsed(); used != 9 {
		t.Errorf("chat tokens used = %d, want 9", used)
	}
}

func TestChatFinishesWithToolCallsWhenTheReplyAsksForOne(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetChatReply(&computev1.ChatResponse{Event: &computev1.ChatResponse_ToolCall{ToolCall: &computev1.ToolCall{Id: "call-1", Name: "search_notes", ArgumentsJson: `{"query":"vet"}`}}})
	client := computev1connect.NewChatServiceClient(http.DefaultClient, server.URL)

	responses, err := readChat(t, client, &computev1.ChatRequest{Messages: []*computev1.ChatMessage{{Role: "user", Text: "Find the vet note"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}

	if len(responses) != 2 || responses[0].GetToolCall().GetName() != "search_notes" {
		t.Fatalf("responses = %v", responses)
	}
	if reason := responses[1].GetFinish().GetReason(); reason != computev1.FinishReason_FINISH_REASON_TOOL_CALLS {
		t.Errorf("reason = %v, want tool calls", reason)
	}
}

func TestChatRefusesARequestIDThatHasRunAndAModelItDoesNotOffer(t *testing.T) {
	server := computetest.NewServer(t, token)
	client := computev1connect.NewChatServiceClient(http.DefaultClient, server.URL)
	turn := &computev1.ChatRequest{RequestId: "turn-1", Messages: []*computev1.ChatMessage{{Role: "user", Text: "Hello"}}}
	if _, err := readChat(t, client, turn); err != nil {
		t.Fatalf("Chat: %v", err)
	}

	if _, err := readChat(t, client, turn); connect.CodeOf(err) != connect.CodeAlreadyExists {
		t.Errorf("retry: err = %v, want ALREADY_EXISTS", err)
	}
	if _, err := readChat(t, client, &computev1.ChatRequest{Model: "another-model"}); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("another model: err = %v, want INVALID_ARGUMENT", err)
	}
	if used := readUsage(t, server)[computev1.Metric_METRIC_CHAT_TOKENS].GetUsed(); used != 1 {
		t.Errorf("chat tokens used = %d, want 1", used)
	}
}

func TestChatOverTheLimitSendsNothing(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetLimit(computev1.Metric_METRIC_CHAT_TOKENS, 2)
	server.SetChatReply(&computev1.ChatResponse{Event: &computev1.ChatResponse_TextDelta{TextDelta: "A long answer"}})
	client := computev1connect.NewChatServiceClient(http.DefaultClient, server.URL)

	responses, err := readChat(t, client, &computev1.ChatRequest{Messages: []*computev1.ChatMessage{{Role: "user", Text: "Tell me"}}})

	if connect.CodeOf(err) != connect.CodeResourceExhausted || len(responses) != 0 {
		t.Fatalf("responses = %v, err = %v, want none and RESOURCE_EXHAUSTED", responses, err)
	}
	if metric := readDetail[*computev1.LimitReached](t, err).GetMetric(); metric != computev1.Metric_METRIC_CHAT_TOKENS {
		t.Errorf("metric = %v, want chat tokens", metric)
	}
}

func TestListModelsOffersTheModelOfTheStandIn(t *testing.T) {
	server := computetest.NewServer(t, token)
	client := computev1connect.NewChatServiceClient(http.DefaultClient, server.URL)

	response, err := client.ListModels(t.Context(), newRequest(&computev1.ListModelsRequest{}, token))
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	models := response.Msg.GetModels()
	if len(models) != 1 || models[0].GetId() != computetest.Model || models[0].GetName() != computetest.ModelName || response.Msg.GetDefaultModel() != computetest.Model {
		t.Errorf("models = %v, default = %q", models, response.Msg.GetDefaultModel())
	}
}

func TestChatCountsTheWordsOfTheWholeReplyWhereverItIsSplit(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetChatReply(
		&computev1.ChatResponse{Event: &computev1.ChatResponse_TextDelta{TextDelta: "Fri"}},
		&computev1.ChatResponse{Event: &computev1.ChatResponse_TextDelta{TextDelta: "day"}},
	)
	client := computev1connect.NewChatServiceClient(http.DefaultClient, server.URL)

	responses, err := readChat(t, client, &computev1.ChatRequest{Messages: []*computev1.ChatMessage{{Role: "user", Text: "When?"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}

	if used := responses[len(responses)-1].GetFinish().GetUsedTokens(); used != 2 {
		t.Errorf("used tokens = %d, want 2", used)
	}
}

func TestChatTruncatesTheReplyToMaxTokensWords(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetChatReply(&computev1.ChatResponse{Event: &computev1.ChatResponse_TextDelta{TextDelta: "The vet is on Friday."}})
	client := computev1connect.NewChatServiceClient(http.DefaultClient, server.URL)

	responses, err := readChat(t, client, &computev1.ChatRequest{MaxTokens: 2, Messages: []*computev1.ChatMessage{{Role: "user", Text: "When?"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}

	if len(responses) != 2 || responses[0].GetTextDelta() != "The vet" {
		t.Fatalf("responses = %v, want the first two words and the finish", responses)
	}
	if finish := responses[1].GetFinish(); finish.GetReason() != computev1.FinishReason_FINISH_REASON_LENGTH || finish.GetUsedTokens() != 3 {
		t.Errorf("finish = %v, want length with 3 tokens", finish)
	}
}
