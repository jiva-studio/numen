package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
)

func goAway(t *testing.T, w world) {
	t.Helper()
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	w.settings.Apply(map[string]string{hostsettings.SettingServer: gone.URL, hostsettings.SettingSignInServer: w.signIn.URL})
}

func TestAServerThatDoesNotAnswerAsksForTheNextConnectionAtOnce(t *testing.T) {
	w := newWorld(t, "session-1")
	goAway(t, w)

	_, err := w.provider.Embed(t.Context(), newComputeCall(), &llm.EmbedRequest{Texts: []string{"passage: Neap tide"}})

	if retryAfter, isTryNext := connection.IsTryNext(err); !isTryNext || retryAfter != 0 {
		t.Errorf("err = %v asking to wait %v, want the next connection at once", err, retryAfter)
	}
}

func TestTheModelsOfAServerThatDoesNotAnswerAreAFailure(t *testing.T) {
	w := newWorld(t, "session-1")
	chooseComputeEarlier(t, w)
	goAway(t, w)

	listed, err := w.provider.ListModels(t.Context(), newComputeCall(), connection.OptionsQuery{Operations: []string{llm.OperationChat}})

	if _, isTryNext := connection.IsTryNext(err); !isTryNext || len(listed.Options) != 0 {
		t.Errorf("models = %v, %v, want the connection unavailable", listed, err)
	}
}

func TestACanceledCallEndsWithTheCancel(t *testing.T) {
	w := newWorld(t, "session-1")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := w.provider.Embed(ctx, newComputeCall(), &llm.EmbedRequest{Texts: []string{"passage: Neap tide"}})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want %v", err, context.Canceled)
	}
}

func redirectToTheStand(t *testing.T, w world, path string) {
	t.Helper()
	redirect := httptest.NewServer(http.RedirectHandler(w.standURL+path, http.StatusTemporaryRedirect))
	t.Cleanup(redirect.Close)
	w.settings.Apply(map[string]string{hostsettings.SettingServer: redirect.URL + "/", hostsettings.SettingSignInServer: w.signIn.URL})
}

func TestAChatDoesNotFollowARedirectOfTheServer(t *testing.T) {
	w := newWorld(t, "session-1")
	redirectToTheStand(t, w, fakecompute.ChatPath)

	_, err := chatWith(t, w, map[string]string{}, newChatRequest("Where does the heron nest?"))

	if err == nil || len(w.stand.ListChatRequests()) != 0 {
		t.Errorf("err = %v with %d chats at the target of the redirect, want a failure and none", err, len(w.stand.ListChatRequests()))
	}
}

func TestATranscriptionDoesNotFollowARedirectOfTheServer(t *testing.T) {
	w := newTranscription(t, "session-1")
	redirectToTheStand(t, w.world, fakecompute.ListenPath)

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if tasks := w.tasks.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason == "" || len(w.stand.ListListenRequests()) != 0 {
		t.Errorf("the tasks are %+v with %d recordings at the target of the redirect, want one that failed and none", tasks, len(w.stand.ListListenRequests()))
	}
}
