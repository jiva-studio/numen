package cloud_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
)

func TestRelay_WaitMessages_ServerLimitsTheRelay_ReturnsTheWaitItNamed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		if _, err := w.Write([]byte(`{"code":"resource_exhausted","message":"too many link calls"}`)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	}))
	t.Cleanup(server.Close)

	_, err := cloud.NewRelay(server.URL, server.Client()).WaitMessages(t.Context(), make([]byte, 16), relay.Scanner, 0, time.Second)

	if limited, ok := errors.AsType[session.RateLimitedError](err); !ok || limited.RetryAfter != 30*time.Second {
		t.Errorf("WaitMessages = %v, want RateLimitedError after 30 seconds", err)
	}
	if !errors.Is(err, session.ErrRateLimited) {
		t.Errorf("WaitMessages = %v, want ErrRateLimited", err)
	}
}

func TestRelay_WaitMessages_ReturnsWhyTheServerEndedTheWait(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
		want   error
	}{
		"the channel is gone":                   {status: http.StatusNotFound, body: `{"code":"not_found"}`, want: relay.ErrChannelGone},
		"another device waits on the same side": {status: http.StatusConflict, body: `{"code":"aborted"}`, want: relay.ErrLinkBusy},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(c.status)
				if _, err := w.Write([]byte(c.body)); err != nil {
					t.Error(err)
				}
			}))
			t.Cleanup(server.Close)

			_, err := cloud.NewRelay(server.URL, server.Client()).WaitMessages(t.Context(), make([]byte, 16), relay.Scanner, 0, time.Second)

			if !errors.Is(err, c.want) {
				t.Errorf("WaitMessages = %v, want %v", err, c.want)
			}
		})
	}
}
