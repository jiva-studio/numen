package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/server"
)

// answer is what the account server sends back for one call: a message in the binary encoding of protobuf, or a Connect
// error in JSON.
type answer struct {
	status int
	body   []byte
}

func encodeBytesField(number byte, value []byte) []byte {
	return append(binary.AppendUvarint([]byte{number<<3 | 2}, uint64(len(value))), value...)
}

func answerChain(chain []byte) answer {
	return answer{status: http.StatusOK, body: encodeBytesField(1, chain)}
}

func answerRefusal(t *testing.T, status int, code, detailType string, detailChain []byte) answer {
	t.Helper()
	refusal := map[string]any{"code": code, "message": "the account server refuses the call"}
	if detailType != "" {
		refusal["details"] = []map[string]string{{
			"type": detailType, "value": base64.RawStdEncoding.EncodeToString(encodeBytesField(1, detailChain)),
		}}
	}
	body, err := json.Marshal(refusal)
	if err != nil {
		t.Fatal(err)
	}
	return answer{status: status, body: body}
}

// accountServer answers the calls in order with its answers, the last one again once they run out, and records the
// bearer of each call.
type accountServer struct {
	mu      sync.Mutex
	answers []answer
	bearers []string
}

func (s *accountServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.bearers = append(s.bearers, r.Header.Get("Authorization"))
	next := s.answers[0]
	if len(s.answers) > 1 {
		s.answers = s.answers[1:]
	}
	s.mu.Unlock()
	if next.status == http.StatusOK {
		w.Header().Set("Content-Type", "application/proto")
	} else {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(next.status)
	if _, err := w.Write(next.body); err != nil {
		return
	}
}

func (s *accountServer) getBearers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.bearers)
}

func serveAccount(t *testing.T, answers ...answer) (*accountServer, string) {
	t.Helper()
	remote := &accountServer{answers: answers}
	web := httptest.NewServer(remote)
	t.Cleanup(web.Close)
	return remote, web.URL
}

// sessions hands out its tokens in order: each refusal of a token moves to the next one. refreshErr fails the new sign-in,
// renewedErr the read of the token after it.
type sessions struct {
	mu         sync.Mutex
	tokens     []string
	asked      int
	refreshed  []string
	refreshErr error
	renewedErr error
}

func (s *sessions) GetToken(context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked++
	if len(s.refreshed) > 0 && s.renewedErr != nil {
		return "", s.renewedErr
	}
	return s.tokens[0], nil
}

func (s *sessions) Refresh(_ context.Context, failed string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshed = append(s.refreshed, failed)
	if s.refreshErr != nil {
		return s.refreshErr
	}
	if len(s.tokens) > 1 {
		s.tokens = s.tokens[1:]
	}
	return nil
}

func TestAccount_SendsTheTokenOfTheSessionAndReturnsTheChainOfTheServer(t *testing.T) {
	t.Parallel()
	remote, address := serveAccount(t, answerChain([]byte("chain-of-the-account")))

	chain, err := server.NewAccount(newServer(address), &sessions{tokens: []string{"session-1"}}).GetAccountChain(t.Context())

	if err != nil || string(chain) != "chain-of-the-account" {
		t.Errorf("GetAccountChain = %q, %v; want the chain of the server", chain, err)
	}
	if got := remote.getBearers(); !slices.Equal(got, []string{"Bearer session-1"}) {
		t.Errorf("bearers = %q, want the token of the session", got)
	}
}

func TestAccount_SignsInAgainOnceWhenTheServerRefusesTheSession(t *testing.T) {
	t.Parallel()
	remote, address := serveAccount(t, answerRefusal(t, http.StatusUnauthorized, "unauthenticated", "", nil), answerChain([]byte("chain-of-the-account")))
	signIn := &sessions{tokens: []string{"session-1", "session-2"}}

	chain, err := server.NewAccount(newServer(address), signIn).GetAccountChain(t.Context())

	if err != nil || string(chain) != "chain-of-the-account" {
		t.Errorf("GetAccountChain = %q, %v; want the chain of the server after a new sign-in", chain, err)
	}
	if got := remote.getBearers(); !slices.Equal(got, []string{"Bearer session-1", "Bearer session-2"}) || !slices.Equal(signIn.refreshed, []string{"session-1"}) {
		t.Errorf("bearers = %q, refreshed %q; want the refused token renewed and the call sent again with the new one", got, signIn.refreshed)
	}
}

func TestAccount_AsksForNoSessionWithoutAServer(t *testing.T) {
	t.Parallel()
	signIn := &sessions{tokens: []string{"session-1"}}

	_, err := server.NewAccount(newServer(""), signIn).GetAccountChain(t.Context())

	if !errors.Is(err, session.ErrNoServer) || signIn.asked != 0 {
		t.Errorf("GetAccountChain = %v after %d sessions asked, want ErrNoServer and no session", err, signIn.asked)
	}
}

func TestAccount_ReadsAnUnknownDeviceAndKeepsTheAnswerOfTheServer(t *testing.T) {
	t.Parallel()
	_, address := serveAccount(t, answerRefusal(t, http.StatusNotFound, "not_found", "", nil))

	err := server.NewAccount(newServer(address), &sessions{tokens: []string{"session-1"}}).EndDeviceSessions(t.Context(), bytes.Repeat([]byte{5}, 32))

	if !errors.Is(err, session.ErrNoDevice) || !errors.Is(err, accountprotocol.ErrNoDevice) {
		t.Errorf("EndDeviceSessions = %v, want ErrNoDevice with the answer of the server", err)
	}
}

func TestAccount_ReturnsTheChainOfTheServerWithAStaleChain(t *testing.T) {
	t.Parallel()
	_, address := serveAccount(t, answerRefusal(t, http.StatusBadRequest, "failed_precondition", "numen.account.v1.ChainStale", []byte("chain-of-the-server")))

	_, err := server.NewAccount(newServer(address), &sessions{tokens: []string{"session-1"}}).AppendChain(t.Context(), []byte("chain-of-this-device"))

	if stale, isStale := errors.AsType[session.ChainStaleError](err); !isStale || string(stale.Head) != "chain-of-the-server" {
		t.Errorf("AppendChain = %v, want ChainStaleError with the chain of the server", err)
	}
}

func TestServer_ReturnsTheChainOfTheServerWithARevokedDevice(t *testing.T) {
	t.Parallel()
	_, address := serveAccount(t, answerRefusal(t, http.StatusUnauthorized, "unauthenticated", "numen.account.v1.DeviceRevoked", []byte("chain-without-this-device")))

	_, err := newServer(address).SignIn(t.Context(), session.Proof{ChallengeID: make([]byte, 16), DeviceSignKey: make([]byte, 32), Signature: make([]byte, 64)})

	if revoked, isRevoked := errors.AsType[session.DeviceRevokedError](err); !isRevoked || string(revoked.Chain) != "chain-without-this-device" {
		t.Errorf("SignIn = %v, want DeviceRevokedError with the chain of the server", err)
	}
}

func TestAccount_ReturnsWhatStopsTheNewSignInAfterARefusedSession(t *testing.T) {
	t.Parallel()
	failed := errors.New("the key store is locked")
	for name, signIn := range map[string]*sessions{
		"a sign-in that fails":        {tokens: []string{"session-1", "session-2"}, refreshErr: failed},
		"a token that cannot be read": {tokens: []string{"session-1", "session-2"}, renewedErr: failed},
	} {
		remote, address := serveAccount(t, answerRefusal(t, http.StatusUnauthorized, "unauthenticated", "", nil), answerChain([]byte("chain-of-the-account")))

		chain, err := server.NewAccount(newServer(address), signIn).GetAccountChain(t.Context())

		if !errors.Is(err, failed) || chain != nil || len(remote.getBearers()) != 1 {
			t.Errorf("%s: GetAccountChain = %q, %v after %d calls; want the failure and no second call", name, chain, err, len(remote.getBearers()))
		}
	}
}

func TestAccount_ReturnsUnauthenticatedWhenTheServerRefusesTheNewSessionToo(t *testing.T) {
	t.Parallel()
	remote, address := serveAccount(t, answerRefusal(t, http.StatusUnauthorized, "unauthenticated", "", nil))

	_, err := server.NewAccount(newServer(address), &sessions{tokens: []string{"session-1", "session-2"}}).GetAccountChain(t.Context())

	if !errors.Is(err, session.ErrUnauthenticated) || len(remote.getBearers()) != 2 {
		t.Errorf("GetAccountChain = %v after %d calls, want ErrUnauthenticated after one new sign-in", err, len(remote.getBearers()))
	}
}
