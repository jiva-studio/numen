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
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/epochtrust"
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

// credentials is the token of each call and the way to sign in again after the server refuses it.
type credentials struct {
	token   func() string
	refresh func(ctx context.Context, failed string) error
}

func newCredentials(cfg Config) credentials {
	return credentials{token: cfg.Token, refresh: cfg.Refresh}
}

func call[T any](ctx context.Context, s credentials, do func() (T, error)) (T, error) {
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
