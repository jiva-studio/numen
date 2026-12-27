package service

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/process/processtest"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

func askTurn(t *testing.T, caller connection.Caller, text string) (string, error) {
	t.Helper()
	stream, err := llm.Chat(t.Context(), caller, newChatRequest(text), connection.PriorityInteractive)
	if err != nil {
		return "", err
	}
	defer func() {
		if err := stream.Close(); err != nil {
			t.Error(err)
		}
	}()
	var reply strings.Builder
	for stream.Next() {
		reply.WriteString(stream.Frame().GetTextDelta())
	}
	return reply.String(), stream.Err()
}

func listChatModels(t *testing.T, caller connection.Caller) {
	t.Helper()
	frames, err := caller.Call(t.Context(), llm.OperationModels, nil, connection.PriorityBackground)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := connection.Collect(frames); err != nil {
		t.Fatal(err)
	}
}

func TestTheTurnsOfAnAgentTaskShareOneSignInAndKeepTheProcess(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetChatModels(fakecompute.ChatModelInfo{ID: "example/heron-small", Name: "Heron Small", Free: true})
	host := processtest.NewHost(t)
	caller := llmtest.NewReleasingCaller(w.provider.roles(), newComputeCall(), host.NewClient(t))
	const turns = 6

	for turn := range turns {
		if reply, err := askTurn(t, caller, "Where does the heron nest?"); err != nil || reply == "" {
			t.Fatalf("turn %d answered %q, %v", turn, reply, err)
		}
		listChatModels(t, caller)
	}

	if got := w.signIn.CountSignIns(); got != 1 {
		t.Errorf("%d turns signed in %d times, want once", turns, got)
	}
	if got := len(w.stand.ListChatRequests()); got != turns {
		t.Errorf("the server got %d chats, want %d", got, turns)
	}
	if releases := host.CountReleases(); releases != 0 {
		t.Errorf("the process was released %d times between the turns, want never", releases)
	}
}

func TestASessionTheServerEndedIsReplacedByOneSignInForTheTurnsAfter(t *testing.T) {
	w := newWorld(t, "session-1", "session-2")
	if _, err := askTurn(t, w.caller, "Hello"); err != nil {
		t.Fatal(err)
	}

	w.stand.AnswerUnauthorized(fakecompute.ChatPath)
	for turn := range 3 {
		if _, err := askTurn(t, w.caller, "Hello again"); err != nil {
			t.Fatalf("turn %d after the server ended the session: %v", turn, err)
		}
	}

	if got := w.signIn.CountSignIns(); got != 2 {
		t.Errorf("sign-ins = %d, want the first and one after the refusal", got)
	}
	var bearers []string
	for _, one := range w.stand.ListBearers() {
		if one.Path == fakecompute.ChatPath {
			bearers = append(bearers, one.Authorization)
		}
	}
	if want := []string{"Bearer session-1", "Bearer session-1", "Bearer session-2", "Bearer session-2", "Bearer session-2"}; !slices.Equal(bearers, want) {
		t.Errorf("the chats carried %q, want %q", bearers, want)
	}
}

func TestASignInOverTheLimitOfTheServerSetsTheConnectionAsideForItsWait(t *testing.T) {
	w := newWorld(t, "session-1")
	w.signIn.LimitChallenges(30 * time.Second)

	_, err := w.provider.Chat(t.Context(), newComputeCall(), newChatRequest("Hello"), func(*llm.ChatFrame) error { return nil })
	_, callerErr := askTurn(t, w.caller, "Hello")

	if retryAfter, isTryNext := connection.IsTryNext(err); !isTryNext || retryAfter != 30*time.Second {
		t.Errorf("a limited sign-in gave %v asking to wait %v, want a try-next waiting 30s", err, retryAfter)
	}
	failed, isAllFailed := errors.AsType[*connection.AllFailedError](callerErr)
	if !isAllFailed || failed.Failures[0].Code != connection.ReasonRateLimited {
		t.Errorf("the caller got %v, want the connection rate limited", callerErr)
	}
	if got := len(w.stand.ListChatRequests()); got != 0 {
		t.Errorf("the server got %d chats without a session, want none", got)
	}
}
