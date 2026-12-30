package service

import (
	"crypto/ed25519"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio/audiotest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/plugintest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools/toolstest"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	accountadapter "github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/account"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/hostaudio"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/httpclient"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/offerfile"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/permission"
)

// fixedClock is the clock of this machine at one moment.
type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func newComputeCall() connection.Call {
	return connection.Call{ConnectionID: "compute-1", Type: "numen-compute"}
}

type world struct {
	provider *provider
	built    services
	caller   connection.Caller
	stand    *fakecompute.Server
	standURL string
	signIn   *signintest.Server
	settings *hostsettings.Store
	health   *healthtest.Host
	now      time.Time
	audio    *audiotest.Host
	identity *accounttest.Fake
	failures *reports
	tools    *toolstest.Host
}

func isSignedForCompute(deviceSignKey, message, signature []byte) bool {
	return len(signature) == ed25519.SignatureSize && identity.VerifyForPlugin(deviceSignKey, pluginID, message, [ed25519.SignatureSize]byte(signature))
}

func newWorld(t *testing.T, tokens ...string) world {
	t.Helper()
	return newWorldWithHTTPClient(t, httpclient.New(), tokens...)
}

func newWorldWithHTTPClient(t *testing.T, httpClient *http.Client, tokens ...string) world {
	t.Helper()
	return newWorldSignedBy(t, httpClient, isSignedForCompute, tokens...)
}

func newWorldSignedBy(t *testing.T, httpClient *http.Client, verify signintest.Verify, tokens ...string) world {
	t.Helper()
	return newWorldWithGate(t, permission.NewOpen(), httpClient, verify, tokens...)
}

func newWorldWithGate(t *testing.T, gate *permission.Gate, httpClient *http.Client, verify signintest.Verify, tokens ...string) world {
	t.Helper()
	plugintest.GrantStorage(t)
	identityHost := accounttest.NewFake(t, pluginID)
	endpoint, err := hostcall.ReadVars(identityHost.BuildVars("plugin-token"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.December, 18, 9, 0, 0, 0, time.UTC)
	clock := fixedClock{now: now}
	signIn := signintest.NewServer(t, clock.Now, verify, tokens...)
	stand := fakecompute.New()
	listener := httptest.NewServer(stand)
	t.Cleanup(listener.Close)
	t.Cleanup(func() { expectSessionBearers(t, stand, tokens) })
	stand.SetModel(embedding.GetComputeModel().Name, embedding.GetComputeModel().Dimensions)
	settings := &hostsettings.Store{}
	settings.Apply(map[string]string{hostsettings.SettingServer: listener.URL + "/", hostsettings.SettingSignInServer: signIn.URL})
	healthHost := healthtest.NewHost(t)
	healthEndpoint, err := hostcall.ReadVars(healthHost.BuildVars("plugin-token"))
	if err != nil {
		t.Fatal(err)
	}
	reportFault := func(what string, err error) { t.Errorf("%s: %v", what, err) }
	failures := &reports{mu: sync.Mutex{}, list: nil}
	toolsHost := toolstest.NewHost(t)
	toolsEndpoint, err := hostcall.ReadVars(toolsHost.BuildVars("plugin-token"))
	if err != nil {
		t.Fatal(err)
	}
	host := machine{
		identity: accountadapter.New(account.NewClient(endpoint)), clock: clock, health: health.NewClient(healthEndpoint), report: reportFault, logFailure: failures.add,
		offers: offerfile.New(cache.GetDataDir), tools: tools.NewHostClient(toolsEndpoint),
		gate: gate,
	}
	audioHost := audiotest.NewHost(t)
	host.audio = hostaudio.New(audioHost.NewClient(t))
	built := build(host, settings, httpClient, httpclient.NewStream(), httpclient.NewStream())
	return world{
		provider: built.provider, built: built, caller: llmtest.NewCaller(built.provider.roles(), newComputeCall()),
		stand: stand, standURL: listener.URL, signIn: signIn, settings: settings, health: healthHost, now: now, audio: audioHost,
		identity: identityHost, tools: toolsHost, failures: failures,
	}
}

func expectSessionBearers(t *testing.T, stand *fakecompute.Server, tokens []string) {
	t.Helper()
	for _, one := range stand.ListBearers() {
		// The public list of models alone is asked without a session.
		if one.Path == fakecompute.ModelsPath && one.Authorization == "" {
			continue
		}
		if token, hasScheme := strings.CutPrefix(one.Authorization, "Bearer "); !hasScheme || !slices.Contains(tokens, token) {
			t.Errorf("the request of %s carried %q, want a session of %q", one.Path, one.Authorization, tokens)
		}
	}
}

func TestTheProfileIsTheComputeModelWithItsPrefixesAndTheServerAsTheSource(t *testing.T) {
	w := newWorld(t, "session-1")

	profile, err := llm.GetProfile(t.Context(), w.caller)

	if err != nil {
		t.Fatal(err)
	}
	if profile.GetModel() != "intfloat/multilingual-e5-large" || profile.GetWidth() != 1024 || profile.GetMaxTokens() != 512 || profile.GetPooling() != "mean" {
		t.Errorf("profile = %v, want the model of the server", profile)
	}
	if profile.GetQueryPrefix() != "query: " || profile.GetDocumentPrefix() != "passage: " {
		t.Errorf("prefixes = %q and %q, want those of the e5 models", profile.GetQueryPrefix(), profile.GetDocumentPrefix())
	}
	if want := "md.numen.compute/numen-compute " + w.standURL; profile.GetSource() != want {
		t.Errorf("source = %q, want %q", profile.GetSource(), want)
	}
	if sent := w.stand.ListEmbedRequests(); len(sent) != 0 {
		t.Errorf("the profile sent %d requests to the server, want none", len(sent))
	}
}

func TestEmbedSendsOnlyTheTextsAndReturnsAVectorForEach(t *testing.T) {
	w := newWorld(t, "session-1")
	texts := []string{"passage: The spring tide came early", "passage: The moon pulls the sea"}

	result, err := llm.Embed(t.Context(), w.caller, &llm.EmbedRequest{Texts: texts}, connection.PriorityBackground)

	if err != nil || len(result.GetVectors()) != 2 || len(result.GetVectors()[0].GetValues()) != embedding.GetComputeModel().Dimensions {
		t.Fatalf("result = %v, %v", result, err)
	}
	sent := w.stand.ListEmbedRequests()
	if len(sent) != 1 || !slices.Equal(sent[0].Input, texts) || sent[0].Model != embedding.GetComputeModel().Name {
		t.Fatalf("the server got %+v, want the two texts in order with the model", sent)
	}
	for _, private := range []string{"compute-1", "numen-compute", "session-1"} {
		if strings.Contains(string(sent[0].Body), private) {
			t.Errorf("the request body carries %q", private)
		}
	}
}

// afterSignIn runs run once the sign-in server answered a sign-in.
type afterSignIn struct {
	next http.RoundTripper
	run  func()
}

func (a afterSignIn) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := a.next.RoundTrip(request)
	if err == nil && strings.HasSuffix(request.URL.Path, accountv1connect.SignInServiceSignInProcedure) {
		a.run()
	}
	return response, err
}

func newWorldWhereTheServerChangesDuringTheSignIn(t *testing.T) (world, *fakecompute.Server, string) {
	t.Helper()
	elsewhere := fakecompute.New()
	elsewhere.SetModel(embedding.GetComputeModel().Name, embedding.GetComputeModel().Dimensions)
	elsewhereListener := httptest.NewServer(elsewhere)
	t.Cleanup(elsewhereListener.Close)
	var settings *hostsettings.Store
	var signInURL string
	httpClient := httpclient.New()
	httpClient.Transport = afterSignIn{next: http.DefaultTransport, run: func() {
		settings.Apply(map[string]string{hostsettings.SettingServer: elsewhereListener.URL, hostsettings.SettingSignInServer: signInURL})
	}}
	w := newWorldWithHTTPClient(t, httpClient, "session-1")
	settings, signInURL = w.settings, w.signIn.URL
	return w, elsewhere, elsewhereListener.URL
}

func TestAnEmbeddingGoesToTheServerTheSessionWasOpenedForWhenTheServerChangesDuringTheSignIn(t *testing.T) {
	w, elsewhere, elsewhereURL := newWorldWhereTheServerChangesDuringTheSignIn(t)

	_, err := llm.Embed(t.Context(), w.caller, &llm.EmbedRequest{Texts: []string{"passage: Low tide at noon"}}, connection.PriorityBackground)

	if sent := elsewhere.ListEmbedRequests(); len(sent) != 0 {
		t.Errorf("the session opened for %s went to %s with %d requests, want none", w.standURL, elsewhereURL, len(sent))
	}
	if sent := w.stand.ListEmbedRequests(); err != nil || len(sent) != 1 {
		t.Errorf("err = %v after %d requests to the server the session was opened for, want one answered", err, len(sent))
	}
}

func TestAReachedLimitSetsTheConnectionAsideUntilTheResetOfTheServer(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetLimitCode(fakecompute.LimitReached)
	request := &llm.EmbedRequest{Texts: []string{"passage: Low tide at noon"}}

	_, err := w.provider.Embed(t.Context(), newComputeCall(), request)
	_, callerErr := llm.Embed(t.Context(), w.caller, request, connection.PriorityBackground)

	retryAfter, isTryNext := connection.IsTryNext(err)
	if want := time.Unix(fakecompute.LimitEnd, 0).Sub(w.now); !isTryNext || retryAfter != want {
		t.Errorf("a call over the limit gave %v asking to wait %v, want a try-next waiting %v", err, retryAfter, want)
	}
	failed, isAllFailed := errors.AsType[*connection.AllFailedError](callerErr)
	if !isAllFailed || failed.Failures[0].Code != connection.ReasonRateLimited {
		t.Errorf("the caller got %v, want the connection rate limited", callerErr)
	}
}

func TestVectorsOfAnotherModelStopTheCall(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetModel("another-model", embedding.GetComputeModel().Dimensions)

	_, err := llm.Embed(t.Context(), w.caller, &llm.EmbedRequest{Texts: []string{"passage: Neap tide"}}, connection.PriorityBackground)

	if stopped, isStopped := errors.AsType[*connection.StoppedError](err); !isStopped || stopped.Code != connection.ReasonInvalidRequest {
		t.Errorf("err = %v, want the call stopped as an invalid request", err)
	}
}

func TestAServerThatDoesNotAnswerSetsTheConnectionAside(t *testing.T) {
	w := newWorld(t, "session-1")
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	w.settings.Apply(map[string]string{hostsettings.SettingServer: gone.URL, hostsettings.SettingSignInServer: w.signIn.URL})

	_, err := llm.Embed(t.Context(), w.caller, &llm.EmbedRequest{Texts: []string{"passage: Neap tide"}}, connection.PriorityBackground)

	if failed, isAllFailed := errors.AsType[*connection.AllFailedError](err); !isAllFailed || failed.Failures[0].Code != connection.ReasonUnavailable {
		t.Errorf("err = %v, want the connection unavailable", err)
	}
}

func TestTheSessionDoesNotFollowARedirectOfTheServer(t *testing.T) {
	w := newWorld(t, "session-1")
	redirect := httptest.NewServer(http.RedirectHandler(w.standURL+fakecompute.EmbeddingsPath, http.StatusTemporaryRedirect))
	t.Cleanup(redirect.Close)
	w.settings.Apply(map[string]string{hostsettings.SettingServer: redirect.URL, hostsettings.SettingSignInServer: w.signIn.URL})

	_, err := llm.Embed(t.Context(), w.caller, &llm.EmbedRequest{Texts: []string{"passage: Neap tide"}}, connection.PriorityBackground)

	if err == nil || len(w.stand.ListEmbedRequests()) != 0 {
		t.Errorf("err = %v with %d requests at the target of the redirect, want a failure and none", err, len(w.stand.ListEmbedRequests()))
	}
}
