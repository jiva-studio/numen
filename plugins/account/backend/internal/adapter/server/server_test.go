package server_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/account/backend/internal/adapter/server"
)

func getNoon() time.Time { return time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC) }

func newServer(address string) *server.Server {
	return server.New(server.Config{Address: func() string { return address }, HTTP: http.DefaultClient, Now: getNoon})
}

func callEverySignInMethod(t *testing.T, remote *server.Server) map[string]error {
	t.Helper()
	key := make([]byte, 32)
	errs := map[string]error{}
	_, errs["GetChallenge"] = remote.GetChallenge(t.Context(), key)
	_, errs["GetChainReadChallenge"] = remote.GetChainReadChallenge(t.Context(), key)
	_, errs["GetAccountDeleteChallenge"] = remote.GetAccountDeleteChallenge(t.Context(), key)
	_, errs["SignIn"] = remote.SignIn(t.Context(), session.Proof{ChallengeID: make([]byte, 16), DeviceSignKey: key, Signature: make([]byte, 64)})
	_, _, errs["GetAccountChainByRoot"] = remote.GetAccountChainByRoot(t.Context(), make([]byte, 16), key, make([]byte, 64))
	return errs
}

func TestServer_GetAddressReturnsTheAddressOfTheSetting(t *testing.T) {
	t.Parallel()
	if got := newServer("https://account.example.org").GetAddress(); got != "https://account.example.org" {
		t.Errorf("GetAddress = %q, want the address of the setting", got)
	}
}

func TestServer_CallsNoServerWhenNoneIsSet(t *testing.T) {
	t.Parallel()
	for method, err := range callEverySignInMethod(t, newServer("")) {
		if !errors.Is(err, session.ErrNoServer) {
			t.Errorf("%s = %v, want ErrNoServer", method, err)
		}
	}
}

func TestServer_CallsNoServerOverPlainHTTPToAnotherComputer(t *testing.T) {
	t.Parallel()
	for method, err := range callEverySignInMethod(t, newServer("http://account.example.org")) {
		if !errors.Is(err, session.ErrInsecureAddress) {
			t.Errorf("%s = %v, want ErrInsecureAddress", method, err)
		}
	}
}

func TestServer_ReadsTheWaitOfAServerThatTakesNoCallForNow(t *testing.T) {
	t.Parallel()
	busy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(accountprotocol.HeaderRetryAfter, "7")
		http.Error(w, "too many requests at once", http.StatusServiceUnavailable)
	}))
	t.Cleanup(busy.Close)

	remote := newServer(busy.URL)
	_, challengeErr := remote.GetChallenge(t.Context(), make([]byte, 32))
	_, signInErr := remote.SignIn(t.Context(), session.Proof{ChallengeID: make([]byte, 16), DeviceSignKey: make([]byte, 32), Signature: make([]byte, 64)})

	for method, err := range map[string]error{"GetChallenge": challengeErr, "SignIn": signInErr} {
		if limited, isLimited := errors.AsType[session.RateLimitedError](err); !isLimited || limited.RetryAfter != 7*time.Second {
			t.Errorf("%s of a busy server = %v, want a RateLimitedError of 7s", method, err)
		}
	}
}

func TestServer_ReachesTheServerWithTheDefaultClientWhenNoneIsGiven(t *testing.T) {
	t.Parallel()
	asked := make(chan struct{}, 8)
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked <- struct{}{}
		http.Error(w, "not here", http.StatusNotFound)
	}))
	t.Cleanup(answering.Close)
	remote := server.New(server.Config{Address: func() string { return answering.URL }, Now: getNoon})

	if _, err := remote.GetChallenge(t.Context(), make([]byte, 32)); err == nil || len(asked) == 0 {
		t.Errorf("GetChallenge without a client = %v after %d requests, want the refusal of the server it reached", err, len(asked))
	}
}
