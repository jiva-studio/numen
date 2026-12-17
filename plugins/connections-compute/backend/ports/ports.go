// Package ports declares what the use cases of the plugin need from the host, the servers and the machine.
package ports

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/recording"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
)

// Clock reads the time of this machine.
type Clock interface {
	Now() time.Time
}

// RequestIDs names the calls of the Compute server, so that a retry of a call is counted once.
type RequestIDs interface {
	NewRequestID() string
}

// Identity is the identity of this device, which the host keeps.
type Identity interface {
	// GetPublicIdentity returns session.ErrNoIdentity where the device holds none.
	GetPublicIdentity(ctx context.Context) (session.Identity, error)
	// SignAsDevice signs the message with the key of the device, under the id of this plugin.
	SignAsDevice(ctx context.Context, message []byte) ([]byte, error)
}

// SignInServer is the server this device signs in to. Its errors are session.ErrUnauthenticated,
// session.ErrUnreachable and session.ErrUpdateRequired where they apply.
type SignInServer interface {
	// GetChallenge asks for a challenge and returns it ready to sign, or an error for one it must not sign.
	GetChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error)
	// SignIn sends the proof and returns the session.
	SignIn(ctx context.Context, proof session.Proof) (session.Session, error)
}

// Sessions gives the token of a live session of this device.
type Sessions interface {
	// GetToken returns the token of a session that lasts at least a minute more, signing in for one if needed.
	GetToken(ctx context.Context) (string, error)
	// Refresh signs in again after the server refused the failed token, unless the session changed since.
	Refresh(ctx context.Context, failed string) error
}

// Embedder is the embedding service of the Compute server. Its errors are those of SignInServer and
// session.LimitReachedError.
type Embedder interface {
	EmbedTexts(ctx context.Context, token string, batch embedding.Batch) (embedding.Vectors, error)
}

// Transcriber is the speech service of the Compute server, with the errors of Embedder.
type Transcriber interface {
	TranscribeFile(ctx context.Context, token string, recording recording.Recording) (recording.Transcript, error)
}

// QueryEmbedder turns search queries into vectors.
type QueryEmbedder interface {
	EmbedQueries(ctx context.Context, queries []string) ([][]float32, error)
}

// OpenPlace returns the search of the index of the core in the vault of the id.
type OpenPlace func(vaultID string) (host.PlaceSearch, error)
