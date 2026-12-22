package service

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

func newChatRequest(text string) *llm.ChatRequest {
	return &llm.ChatRequest{Messages: []*llm.ChatMessage{{Role: "user", Text: text}}}
}

type chatAnswer struct {
	text   string
	calls  []*llm.ToolCall
	finish *llm.ChatFinish
}

func chatWith(t *testing.T, w world, options map[string]string, request *llm.ChatRequest) (chatAnswer, error) {
	t.Helper()
	call := newComputeCall()
	call.Options = options
	var text strings.Builder
	var calls []*llm.ToolCall
	finish, err := llmtest.Chat(t.Context(), w.provider.roles(), call, request, func(frame *llm.ChatFrame) error {
		text.WriteString(frame.GetTextDelta())
		if one := frame.GetToolCall(); one != nil {
			calls = append(calls, one)
		}
		return nil
	})
	return chatAnswer{text: text.String(), calls: calls, finish: finish}, err
}

func TestChatStreamsTheReplyOfTheModelTheRowNames(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetReplies(fakecompute.Reply{Text: "The heron nests by the reeds.", ToolCalls: nil})

	answer, err := chatWith(t, w, map[string]string{llm.OptionModel: "example/heron-small"}, newChatRequest("Where does the heron nest?"))

	if err != nil || answer.text != "The heron nests by the reeds." || len(answer.calls) != 0 || answer.finish.GetReason() != llm.FinishReason_FINISH_REASON_STOP {
		t.Fatalf("answer %+v, err %v", answer, err)
	}
	sent := w.stand.ListChatRequests()
	if len(sent) != 1 || sent[0].Model != "example/heron-small" || !sent[0].Stream || *sent[0].Messages[0].Content != "Where does the heron nest?" {
		t.Fatalf("the server got %+v, want the message for the model of the row, streamed", sent)
	}
	for _, private := range []string{"compute-1", "numen-compute", "session-1"} {
		if strings.Contains(string(sent[0].Body), private) {
			t.Errorf("the request body carries %q", private)
		}
	}
}

func TestAChatCarriesTheSessionIDOfItsRequestAndNoneWithoutOne(t *testing.T) {
	w := newWorld(t, "session-1")
	named := newChatRequest("Where does the heron nest?")
	named.SessionId = "talk-heron"

	for _, request := range []*llm.ChatRequest{named, newChatRequest("Hello")} {
		if _, err := chatWith(t, w, map[string]string{}, request); err != nil {
			t.Fatal(err)
		}
	}

	sent := w.stand.ListChatRequests()
	if len(sent) != 2 || !strings.Contains(string(sent[0].Body), `"session_id":"talk-heron"`) || strings.Contains(string(sent[1].Body), "session_id") {
		t.Errorf("the server got %+v, want the session_id in the first body alone", sent)
	}
}

func TestAChatGoesToTheServerTheSessionWasOpenedForWhenTheServerChangesDuringTheSignIn(t *testing.T) {
	w, elsewhere, elsewhereURL := newWorldWhereTheServerChangesDuringTheSignIn(t)

	_, err := chatWith(t, w, map[string]string{}, newChatRequest("Where does the heron nest?"))

	if sent := elsewhere.ListChatRequests(); len(sent) != 0 {
		t.Errorf("the session opened for %s went to %s with %d chats, want none", w.standURL, elsewhereURL, len(sent))
	}
	if sent := w.stand.ListChatRequests(); err != nil || len(sent) != 1 {
		t.Errorf("err = %v after %d chats with the server the session was opened for, want one answered", err, len(sent))
	}
}

func TestChatAsksTheDefaultModelForARowThatNamesNone(t *testing.T) {
	w := newWorld(t, "session-1")

	if _, err := chatWith(t, w, map[string]string{}, newChatRequest("Hello")); err != nil {
		t.Fatal(err)
	}

	if sent := w.stand.ListChatRequests(); len(sent) != 1 || sent[0].Model != chatmodel.DefaultID {
		t.Errorf("the server got %+v, want the default model", sent)
	}
}

// The model a row that names none is answered with is the free one of the server, so an account without a plan gets an
// answer.
func TestChatAsksTheFreeModelOfTheServerForARowThatNamesNone(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-large"}, fakecompute.ChatModelInfo{ID: fakecompute.FreeChatModel, Free: true})
	w.stand.SetAccountWithoutPlan()

	answer, err := chatWith(t, w, map[string]string{}, newChatRequest("Hello"))

	if sent := w.stand.ListChatRequests(); err != nil || answer.text == "" || len(sent) != 1 || sent[0].Model != fakecompute.FreeChatModel {
		t.Errorf("answer %+v, err %v after %+v, want one answer of the free model", answer, err, sent)
	}
}

// A model outside the plan of the account is asked again as the free model the account may use, once, with no new
// sign-in.
func TestChatOfAModelOutsideThePlanIsAnsweredByTheFreeModel(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-large"}, fakecompute.ChatModelInfo{ID: "example/wren-lite", Free: true})
	w.stand.SetAccountWithoutPlan()
	w.stand.SetReplies(fakecompute.Reply{Text: "By the reeds."})

	answer, err := chatWith(t, w, map[string]string{llm.OptionModel: "example/heron-large"}, newChatRequest("Where does the heron nest?"))

	if err != nil || answer.text != "By the reeds." {
		t.Fatalf("answer %+v, err %v, want the answer of the free model", answer, err)
	}
	var models []string
	for _, one := range w.stand.ListChatRequests() {
		models = append(models, one.Model)
	}
	if !slices.Equal(models, []string{"example/heron-large", "example/wren-lite"}) {
		t.Errorf("the server got chats for %v, want the refused model, then the free one", models)
	}
}

// Where the server lists no free model, a model outside the plan stops the call as needing payment.
func TestChatOfAModelOutsideThePlanStopsWhereNoModelIsFree(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-large"})
	w.stand.SetAccountWithoutPlan()

	call := newComputeCall()
	call.Options = map[string]string{llm.OptionModel: "example/heron-large"}

	_, err := w.provider.Chat(t.Context(), call, newChatRequest("Hello"), func(*llm.ChatFrame) error { return nil })

	if !connection.IsStop(err) || err.Error() != connection.ReasonPaymentRequired.String() {
		t.Errorf("err = %v, want a stop for payment", err)
	}
	if sent := w.stand.ListChatRequests(); len(sent) != 1 {
		t.Errorf("the server got %d chats, want the one refused", len(sent))
	}
}

func TestChatStreamsTheToolCallsOfTheModel(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetReplies(fakecompute.Reply{Text: "", ToolCalls: []fakecompute.ToolCall{{Name: "note_create", Arguments: `{"title":"Heron"}`}}})

	answer, err := chatWith(t, w, map[string]string{}, newChatRequest("Make a note on the heron"))

	calls := answer.calls
	if err != nil || len(calls) != 1 || calls[0].GetName() != "note_create" || calls[0].GetArgumentsJson() != `{"title":"Heron"}` {
		t.Fatalf("calls %v, err %v, want the one call of the model", calls, err)
	}
	if finish := answer.finish; finish.GetReason() != llm.FinishReason_FINISH_REASON_TOOL_CALLS {
		t.Errorf("finish = %v, want tool calls", finish)
	}
}

func TestAChatOverTheLimitSetsTheConnectionAsideUntilTheResetOfTheServer(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTokenLimit(0)

	_, err := w.provider.Chat(t.Context(), newComputeCall(), newChatRequest("Hello"), func(*llm.ChatFrame) error { return nil })

	retryAfter, isTryNext := connection.IsTryNext(err)
	if want := time.Unix(fakecompute.LimitEnd, 0).Sub(w.now); !isTryNext || retryAfter != want {
		t.Errorf("a chat over the limit gave %v asking to wait %v, want a try-next waiting %v", err, retryAfter, want)
	}
}

func TestAChatTheServerRefusesIsLoggedWithTheModelAndWhatTheServerAnswered(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTokenLimit(0)

	if _, err := chatWith(t, w, map[string]string{llm.OptionModel: "example/heron-small"}, newChatRequest("Where does the heron nest?")); err == nil {
		t.Fatal("the chat over the limit was answered")
	}

	until := time.Unix(fakecompute.LimitEnd, 0).UTC().Format(time.DateOnly)
	want := "chat with example/heron-small: the monthly limit is reached until " + until +
		"\nthe Compute server answered 429 Too Many Requests: \"LIMIT_REACHED\" the limit is reached"
	if got := w.failures.take(); !slices.Equal(got, []string{want}) {
		t.Errorf("the log is %q, want %q", got, want)
	}
}

func TestAnAnsweredOrCanceledChatLogsNothing(t *testing.T) {
	w := newWorld(t, "session-1")
	if _, err := chatWith(t, w, map[string]string{}, newChatRequest("Where does the heron nest?")); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := w.provider.Chat(canceled, newComputeCall(), newChatRequest("And the wren?"), func(*llm.ChatFrame) error { return nil })

	if got := w.failures.take(); err == nil || len(got) != 0 {
		t.Errorf("the log is %q after a canceled chat that ended with %v, want nothing", got, err)
	}
}

func TestChatSignsInAgainWhenTheServerEndedTheSession(t *testing.T) {
	w := newWorld(t, "session-1", "session-2")
	if _, err := chatWith(t, w, map[string]string{}, newChatRequest("Hello")); err != nil {
		t.Fatal(err)
	}

	w.stand.SetToken("session-2")
	_, err := chatWith(t, w, map[string]string{}, newChatRequest("Hello again"))

	if err != nil || w.signIn.CountSignIns() != 2 {
		t.Errorf("err = %v after %d sign-ins, want an answer after a second sign-in", err, w.signIn.CountSignIns())
	}
}

func TestTheModelsOfTheServerAreListedWithTheDefaultFirst(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetChatModels(
		fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small"},
		fakecompute.ChatModelInfo{ID: chatmodel.DefaultID, Name: "Gemini Flash"},
		fakecompute.ChatModelInfo{ID: "example/wren", Name: ""},
	)
	chooseComputeEarlier(t, w)

	listed, err := w.provider.ListModels(t.Context(), newComputeCall(), connection.OptionsQuery{Operations: []string{llm.OperationChat}})

	want := []connection.Option{
		{Value: chatmodel.DefaultID, Title: "Gemini Flash"},
		{Value: "example/heron-small", Title: "Heron Small"},
		{Value: "example/wren", Title: "example/wren"},
	}
	if err != nil || len(listed.Options) != len(want) || listed.IsPartial {
		t.Fatalf("models = %v, %v, want %v", listed, err, want)
	}
	for i, one := range want {
		if listed.Options[i] != one {
			t.Errorf("model %d = %v, want %v", i, listed.Options[i], one)
		}
	}
}

func TestEveryDeviceDetectsOneConnectionOfNumenCompute(t *testing.T) {
	w := newWorld(t, "session-1")

	found, err := detectConnections(t.Context(), connection.Call{Type: "numen-compute"})

	if err != nil || len(found) != 1 || found[0].Name != "Numen Compute" {
		t.Errorf("detected %v, %v, want the one connection of Numen Compute", found, err)
	}
	if _, isServed := w.provider.roles()[connection.OperationDetected]; !isServed {
		t.Error("the provider does not answer connections.detected")
	}
}

func chooseComputeEarlier(t *testing.T, w world) {
	t.Helper()
	w.built.offer.Record(t.Context(), nil)
}

func TestTheModelsBeforeComputeWasChosenAreBundledAndAskNoServer(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-large", Name: "Heron Large", Free: false})

	listed, err := w.provider.ListModels(t.Context(), newComputeCall(), connection.OptionsQuery{Operations: []string{llm.OperationChat}})

	want := []connection.Option{{Value: chatmodel.DefaultID, Title: chatmodel.DefaultID}}
	if err != nil || !slices.Equal(listed.Options, want) || !listed.IsPartial {
		t.Errorf("models = %v, %v, want the default model alone, partial", listed, err)
	}
	if w.stand.CountModelLists() != 0 || w.signIn.CountSignIns() != 0 {
		t.Errorf("the list asked the Compute server %d times and signed in %d times, want neither", w.stand.CountModelLists(), w.signIn.CountSignIns())
	}
}

func TestTheNextProcessAsksTheServerForTheModelsOnceComputeWasChosen(t *testing.T) {
	w := newWorld(t, "session-1")
	w.useCompute(t)
	next := newWorld(t, "session-2")
	next.stand.SetChatModels(
		fakecompute.ChatModelInfo{ID: chatmodel.DefaultID, Name: "Gemini Flash", Free: true},
		fakecompute.ChatModelInfo{ID: "example/heron-large", Name: "Heron Large", Free: false},
	)

	ids := listModelIDs(t, next)

	if !slices.Equal(ids, []string{chatmodel.DefaultID, "example/heron-large"}) || next.stand.CountModelLists() != 1 {
		t.Errorf("models = %v after %d requests, want the public list of the server", ids, next.stand.CountModelLists())
	}
	if next.signIn.CountSignIns() != 0 {
		t.Errorf("the list signed in %d times, want none", next.signIn.CountSignIns())
	}
}

func listModelIDs(t *testing.T, w world) []string {
	t.Helper()
	listed, err := w.provider.ListModels(t.Context(), newComputeCall(), connection.OptionsQuery{Operations: []string{llm.OperationChat}})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(listed.Options))
	for _, one := range listed.Options {
		ids = append(ids, one.Value)
	}
	return ids
}

func TestTheModelsOfAnEarlierChoiceAreListedFromThePublicListWithoutASignIn(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetChatModels(
		fakecompute.ChatModelInfo{ID: chatmodel.DefaultID, Name: "Gemini Flash", Free: true},
		fakecompute.ChatModelInfo{ID: "example/heron-large", Name: "Heron Large", Free: false},
	)
	w.stand.SetAccountModels(fakecompute.ChatModelInfo{ID: chatmodel.DefaultID, Name: "Gemini Flash", Free: true})
	chooseComputeEarlier(t, w)

	ids := listModelIDs(t, w)

	if !slices.Equal(ids, []string{chatmodel.DefaultID, "example/heron-large"}) {
		t.Errorf("models = %v, want the public list", ids)
	}
	if got := w.signIn.CountSignIns(); got != 0 {
		t.Errorf("the list signed in %d times, want none", got)
	}
}

func TestTheModelsAreListedForTheAccountWhileASessionLives(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetChatModels(
		fakecompute.ChatModelInfo{ID: chatmodel.DefaultID, Name: "Gemini Flash", Free: true},
		fakecompute.ChatModelInfo{ID: "example/heron-large", Name: "Heron Large", Free: false},
	)
	w.stand.SetAccountModels(fakecompute.ChatModelInfo{ID: chatmodel.DefaultID, Name: "Gemini Flash", Free: true})
	if _, err := chatWith(t, w, map[string]string{}, newChatRequest("Hello")); err != nil {
		t.Fatal(err)
	}

	ids := listModelIDs(t, w)

	if !slices.Equal(ids, []string{chatmodel.DefaultID}) {
		t.Errorf("models = %v, want the models of the account", ids)
	}
}

func TestTheModelsAreListedFromThePublicListWhenTheServerEndedTheSession(t *testing.T) {
	w := newWorld(t, "session-1", "session-2")
	w.stand.SetChatModels(
		fakecompute.ChatModelInfo{ID: chatmodel.DefaultID, Name: "Gemini Flash", Free: true},
		fakecompute.ChatModelInfo{ID: "example/heron-large", Name: "Heron Large", Free: false},
	)
	if _, err := chatWith(t, w, map[string]string{}, newChatRequest("Hello")); err != nil {
		t.Fatal(err)
	}
	w.stand.SetToken("session-2")

	ids := listModelIDs(t, w)

	if !slices.Equal(ids, []string{chatmodel.DefaultID, "example/heron-large"}) {
		t.Errorf("models = %v, want the public list", ids)
	}
	if got := w.signIn.CountSignIns(); got != 1 {
		t.Errorf("signed in %d times, want only the sign-in of the chat", got)
	}
}

func TestTheFirstChatOfADeviceWithoutIdentityCreatesTheIdentityAndAnswers(t *testing.T) {
	w := newWorld(t, "session-1")
	w.identity.RemoveIdentity()
	w.stand.SetReplies(fakecompute.Reply{Text: "The heron nests by the reeds.", ToolCalls: nil})

	answer, err := chatWith(t, w, map[string]string{}, newChatRequest("Where does the heron nest?"))

	if err != nil || answer.text != "The heron nests by the reeds." {
		t.Fatalf("answer %+v, err %v; want the reply", answer, err)
	}
	if w.identity.CreateCount() != 1 || w.identity.Public().AccountFingerprint == "" {
		t.Errorf("identities made = %d, want the one the chat made", w.identity.CreateCount())
	}
}

func TestListingTheModelsOfADeviceWithoutIdentityCreatesNone(t *testing.T) {
	w := newWorld(t, "session-1")
	w.identity.RemoveIdentity()
	w.stand.SetChatModels(fakecompute.ChatModelInfo{ID: chatmodel.DefaultID, Name: "Gemini Flash", Free: true})

	ids := listModelIDs(t, w)

	if !slices.Equal(ids, []string{chatmodel.DefaultID}) || w.signIn.CountSignIns() != 0 {
		t.Errorf("models = %v after %d sign-ins, want the bundled list without a sign-in", ids, w.signIn.CountSignIns())
	}
	if w.identity.CreateCount() != 0 || w.identity.Public().AccountFingerprint != "" {
		t.Errorf("identities made = %d, want none", w.identity.CreateCount())
	}
}
