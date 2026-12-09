// Package cloud is the catalog, the revisions, the blobs, the chain, the restore epoch and the subscription of the account on the sync server,
// reached through the protocol library. A call without a session signs in before it is sent, so a device that cannot sign in sends
// nothing, and a call the server refuses for want of a session signs in again once.
package cloud

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/epochtrust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Config is where the server is, what reaches it, the session token of each call and how to sign in again.
type Config struct {
	Address        string
	HTTP           *http.Client
	Token          func() string
	Refresh        func(ctx context.Context, failed string) error
	Stream         *http.Client
	Storage        *http.Client
	StorageTimeout time.Duration
	Clock          ports.Clock
	Jitter         ports.Jitter
	Roots          Roots
	Now            func() time.Time
	Serials        epochtrust.Serials
}

// busyWaits is how many times a call waits for a server that takes no call for now, and longestBusyWait the longest
// wait it asks for that a call waits out; a longer one fails the call at once.
const (
	busyWaits       = 3
	longestBusyWait = 10 * time.Second
)

// credentials is the token of each call, the way to sign in again after the server refuses it, and the clock a call
// waits for a busy server with.
type credentials struct {
	token   func() string
	refresh func(ctx context.Context, failed string) error
	clock   ports.Clock
}

func newCredentials(cfg Config) credentials {
	return credentials{token: cfg.Token, refresh: cfg.Refresh, clock: cfg.Clock}
}

// getRPC returns the client of the calls of the server, which keeps the wait a busy server asks for.
func (cfg Config) getRPC() *http.Client {
	if cfg.HTTP == nil {
		return nil
	}
	rpc := *cfg.HTTP
	rpc.Transport = syncclient.BusyTransport{Next: cfg.HTTP.Transport}
	return &rpc
}

// call sends a call with the session, signs in again once when the server refuses the session, and sends it again
// after the wait a server that takes no call for now names, up to busyWaits times.
func call[T any](ctx context.Context, s credentials, do func() (T, error)) (T, error) {
	for waits := 0; ; waits++ {
		result, err := callSigned(ctx, s, do)
		wait, isBusy := getBusyWait(err)
		if !isBusy || waits == busyWaits || s.clock == nil {
			return result, err
		}
		if waitErr := s.clock.Wait(ctx, wait); waitErr != nil {
			return result, errors.Join(err, waitErr)
		}
	}
}

func getBusyWait(err error) (time.Duration, bool) {
	limited, isLimited := errors.AsType[session.RateLimitedError](err)
	return limited.RetryAfter, isLimited && limited.RetryAfter > 0 && limited.RetryAfter <= longestBusyWait
}

func callSigned[T any](ctx context.Context, s credentials, do func() (T, error)) (T, error) {
	used := s.token()
	if used == "" {
		if err := s.refresh(ctx, used); err != nil {
			var none T
			return none, classifyError(err)
		}
		used = s.token()
	}
	result, err := do()
	if !errors.Is(err, syncprotocol.ErrUnauthenticated) {
		return result, classifyError(err)
	}
	if refreshErr := s.refresh(ctx, used); refreshErr != nil {
		var none T
		return none, classifyError(refreshErr)
	}
	result, err = do()
	return result, classifyError(err)
}
