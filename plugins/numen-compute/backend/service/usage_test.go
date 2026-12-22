package service

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/plugintest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
)

func getResetTime() time.Time { return time.Date(2027, time.January, 13, 21, 38, 47, 0, time.UTC) }

// usageAnswer is what a window reads of GetUsage: the usage, or the code of the error.
type usageAnswer struct {
	api.GetUsageResponse
	Code server.ErrorCode `json:"code"`
}

func (w world) readUsage(t *testing.T) usageAnswer {
	t.Helper()
	handler, err := servertest.NewHandler(map[string]string{hostcall.PluginTokenEnv: mountedToken, hostcall.HostPortEnv: "1"}, func(s *server.Server) error {
		return w.built.usage.Mount(s.NewAPI(api.Service))
	})
	if err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer(handler)
	defer web.Close()
	return postUsage(t, web.URL)
}

func postUsage(t *testing.T, address string) usageAnswer {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address+"/md.numen.compute/GetUsage", bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+mountedToken)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var answer usageAnswer
	if err := json.Unmarshal(body, &answer); err != nil {
		t.Fatalf("GetUsage answered %d %q", response.StatusCode, body)
	}
	return answer
}

func TestGetUsageAnswersThePercentAndTheResetTimeOfTheServer(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetUsage(42, getResetTime())

	first, second := w.readUsage(t), w.readUsage(t)

	want := usageAnswer{GetUsageResponse: api.GetUsageResponse{Percent: 42, ResetsAt: "2027-01-13T21:38:47Z"}, Code: ""}
	if first != want || second != want {
		t.Errorf("usage = %+v and then %+v, want %+v", first, second, want)
	}
	if w.signIn.CountSignIns() != 1 || w.stand.CountUsageReads() != 2 {
		t.Errorf("%d sign-ins and %d reads, want one session for both reads", w.signIn.CountSignIns(), w.stand.CountUsageReads())
	}
}

func TestGetUsageWithoutAnIdentityAsksNoServerAndCreatesNone(t *testing.T) {
	w := newWorld(t, "session-1")
	w.identity.RemoveIdentity()
	created := w.identity.CreateCount()

	answer := w.readUsage(t)

	if answer.Code != server.CodeFailedPrecondition {
		t.Errorf("the answer is %+v, want the code %q", answer, server.CodeFailedPrecondition)
	}
	if w.signIn.CountSignIns() != 0 || w.stand.CountUsageReads() != 0 || w.identity.CreateCount() != created {
		t.Errorf("%d sign-ins, %d reads and %d identities created, want none", w.signIn.CountSignIns(), w.stand.CountUsageReads(), w.identity.CreateCount()-created)
	}
	if got := w.failures.take(); len(got) != 0 {
		t.Errorf("the log has %q, want nothing: a device without an identity is no failure", got)
	}
}

func TestGetUsageSignsInAgainWhenTheServerEndedTheSession(t *testing.T) {
	w := newWorld(t, "session-1", "session-2")
	w.stand.SetUsage(75, getResetTime())
	w.readUsage(t)

	w.stand.SetToken("session-2")
	answer := w.readUsage(t)

	if answer.Percent != 75 || w.signIn.CountSignIns() != 2 {
		t.Errorf("the answer is %+v after %d sign-ins, want 75 percent after a second one", answer, w.signIn.CountSignIns())
	}
}

func TestGetUsageOfAServerThatDoesNotAnswerIsUnavailable(t *testing.T) {
	w := newWorld(t, "session-1")
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	w.settings.Apply(map[string]string{hostsettings.SettingServer: gone.URL, hostsettings.SettingSignInServer: w.signIn.URL})

	answer := w.readUsage(t)

	if answer.Code != server.CodeUnavailable || answer.ResetsAt != "" {
		t.Errorf("the answer is %+v, want the code %q alone", answer, server.CodeUnavailable)
	}
	if got := w.failures.take(); len(got) != 1 {
		t.Errorf("the log has %q, want the one failure", got)
	}
}

func TestALookAtTheUsageIsNoUseOfCompute(t *testing.T) {
	w := newWorld(t, "session-1")

	w.readUsage(t)
	w.built.offer.Check(t.Context())
	listChatModels(t, w.caller)

	if w.built.offer.IsAvailable() || w.tools.CountReports() != 0 {
		t.Errorf("the agent is offered the transcription: %v, after %d tool change reports, want no offer", w.built.offer.IsAvailable(), w.tools.CountReports())
	}
	if w.stand.CountModelLists() != 0 {
		t.Errorf("the server was asked for its models %d times, want never before Compute is used", w.stand.CountModelLists())
	}
}

func TestTheMountedBackendServesTheUsage(t *testing.T) {
	plugintest.GrantStorage(t)
	identityHost := accounttest.NewFake(t, pluginID)
	signIn := signintest.NewServer(t, clock.System{}.Now, isSignedForCompute, "session-1")
	stand := fakecompute.New("session-1")
	stand.SetUsage(42, getResetTime())
	listener := httptest.NewServer(stand)
	t.Cleanup(listener.Close)
	m := mountBackend(t, newHostOf(t, map[string]map[string]string{"numen.v1.HostAccountService": identityHost.BuildVars(mountedToken)}))
	m.configure(t, map[string]string{hostsettings.SettingServer: listener.URL, hostsettings.SettingSignInServer: signIn.URL})
	if signIn.CountSignIns() != 0 || stand.CountUsageReads() != 0 {
		t.Fatalf("%d sign-ins and %d reads before the usage is asked for, want none", signIn.CountSignIns(), stand.CountUsageReads())
	}

	answer := postUsage(t, m.url)

	if answer.Percent != 42 || answer.ResetsAt != "2027-01-13T21:38:47Z" {
		t.Errorf("the usage is %+v, want 42 percent until 13 January 2027", answer)
	}
}
