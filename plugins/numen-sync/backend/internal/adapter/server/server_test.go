package server_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/server"
)

func TestARefusedChallengeReadsAsTheSessionErrorAndKeepsTheRequestID(t *testing.T) {
	for _, tc := range []struct {
		status  int
		code    string
		details string
		want    error
	}{
		{http.StatusUnauthorized, "unauthenticated", "", session.ErrUnauthenticated},
		{http.StatusServiceUnavailable, "unavailable", "", session.ErrUnreachable},
		{http.StatusBadRequest, "failed_precondition", `{"type":"numen.account.v1.UpdateRequired","value":""}`, session.ErrUpdateRequired},
	} {
		refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Request-ID", "41aa0c9e2b7d3f60")
			w.WriteHeader(tc.status)
			if _, err := w.Write([]byte(`{"code":"` + tc.code + `","message":"refused","details":[` + tc.details + `]}`)); err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(refusing.Close)
		sync := server.New(server.Config{Address: refusing.URL, HTTP: &http.Client{}, Now: getNoon})

		_, err := sync.GetChallenge(t.Context(), make([]byte, 32))

		if !errors.Is(err, tc.want) {
			t.Errorf("%s: GetChallenge = %v, want %v", tc.code, err, tc.want)
		}
		if got := syncprotocol.GetRequestID(err); got != "41aa0c9e2b7d3f60" {
			t.Errorf("%s: request id = %q, want the id of the server", tc.code, got)
		}
	}
}

func getNoon() time.Time { return time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC) }

func TestASignInRefusedForADeletedAccountReadsAsErrAccountDeleted(t *testing.T) {
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		body := `{"code":"unauthenticated","message":"refused","details":[{"type":"numen.account.v1.AccountDeleted","value":""}]}`
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(refusing.Close)
	sync := server.New(server.Config{Address: refusing.URL, HTTP: &http.Client{}, Now: getNoon})

	_, err := sync.SignIn(t.Context(), session.Proof{ChallengeID: make([]byte, 16), DeviceSignKey: make([]byte, 32), Signature: make([]byte, 64), Chain: []byte("chain")})

	if !errors.Is(err, session.ErrAccountDeleted) {
		t.Errorf("SignIn = %v, want session.ErrAccountDeleted", err)
	}
	if errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("SignIn = %v, want no session.ErrUnauthenticated: the refusal says why", err)
	}
}
