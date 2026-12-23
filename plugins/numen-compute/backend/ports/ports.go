// Package ports declares what the use cases of the plugin need from the host, the servers and the machine.
package ports

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/usage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/web"
)

// Health is the list of health items of the host, where the plugin says what does not work.
type Health interface {
	Report(ctx context.Context, item health.Item) error
	Clear(ctx context.Context, key string) error
}

// Clock reads the time of this machine.
type Clock interface {
	Now() time.Time
}

// Identity is the identity of this device, which the host keeps.
type Identity interface {
	// GetPublicIdentity returns session.ErrNoIdentity where the device holds none.
	GetPublicIdentity(ctx context.Context) (session.Identity, error)
	// GetOrCreateIdentity returns the identity of the device, which the host creates where there is none.
	GetOrCreateIdentity(ctx context.Context) (session.Identity, error)
	// SignAsDevice signs the message with the key of the device, under the id of this plugin.
	SignAsDevice(ctx context.Context, message []byte) ([]byte, error)
}

// SignInServer is the server this device signs in to. Its errors are session.ErrUnauthenticated,
// session.ErrUnreachable, session.ErrUpdateRequired and session.SignInLimitedError where they apply.
type SignInServer interface {
	// GetChallenge asks for a challenge and returns it ready to sign, or an error for one it must not sign.
	GetChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error)
	// SignIn sends the proof and returns the session.
	SignIn(ctx context.Context, proof session.Proof) (session.Session, error)
}

// Servers gives the server addresses the settings hold now.
type Servers interface {
	GetAddresses() session.Addresses
}

// LiveSession gives the session of this device while it lives, without signing in.
type LiveSession interface {
	// GetLiveAccess returns the token of a session that lasts at least a minute more with the server addresses it was
	// opened for, or an empty token with the server addresses the settings hold now.
	GetLiveAccess(ctx context.Context) (session.Access, error)
}

// AccessSessions gives the token of a live session of this device with the server addresses it was opened for.
type AccessSessions interface {
	// GetAccess returns the token of a session that lasts at least a minute more with the server addresses it was opened
	// for, signing in for one if needed and creating the identity of the device where there is none. It is called for a
	// request a person made.
	GetAccess(ctx context.Context) (session.Access, error)
	// Refresh signs in again after the server refused the failed token, unless the session changed since.
	Refresh(ctx context.Context, failed string) error
}

// ExistingIdentitySessions gives the token of a live session of a device that holds an identity.
type ExistingIdentitySessions interface {
	// GetExistingAccess returns what AccessSessions.GetAccess does for the identity the device holds, and
	// session.ErrNoIdentity where it holds none. It creates no identity.
	GetExistingAccess(ctx context.Context) (session.Access, error)
	// Refresh signs in again after the server refused the failed token, unless the session changed since.
	Refresh(ctx context.Context, failed string) error
}

// Embedder is the embedding service of the Compute server. Its errors are session.ErrUnauthenticated,
// session.ErrUnreachable, session.ErrInsecureAddress and session.LimitReachedError.
type Embedder interface {
	// EmbedTexts sends the batch with the session of token to the Compute server at address.
	EmbedTexts(ctx context.Context, address, token string, batch embedding.Batch) (embedding.Vectors, error)
}

// Chatter is the chat service of the Compute server. Its errors are those of Embedder.
type Chatter interface {
	// Chat sends the request with the session of token to the Compute server at address and the frames of the next turn
	// of the model as they arrive, and returns why the turn ended.
	Chat(ctx context.Context, address, token, model string, request *llm.ChatRequest, send func(*llm.ChatFrame) error) (*llm.ChatFinish, error)
	// ListModels returns the chat models the Compute server at address offers, in its order: those the account of the
	// session may use, or the public list for an empty token.
	ListModels(ctx context.Context, address, token string) ([]chatmodel.Model, error)
}

// SpeechServer is the transcription service of the Compute server. Its errors are those of Embedder.
type SpeechServer interface {
	// TranscribeRecording sends the recording as it is with the session of token to the Compute server at address and
	// returns the stretches of speech heard in it, in order.
	TranscribeRecording(ctx context.Context, address, token string, recording transcript.Recording) ([]transcript.Cue, error)
}

// UsageServer is the usage of the allowance the Compute server counts. Its errors are those of Embedder.
type UsageServer interface {
	// GetUsage returns the usage of the account of the session of token from the Compute server at address.
	GetUsage(ctx context.Context, address, token string) (usage.Usage, error)
}

// WebServer is the search of the web and the reading of a page of the Compute server. Its errors are those of
// Embedder, and web.PageUnreadError for a page the server could not read.
type WebServer interface {
	// SearchWeb runs the search with the session of token at the Compute server at address and returns its results.
	SearchWeb(ctx context.Context, address, token string, search web.Search) ([]web.Result, error)
	// FetchPage reads the page at pageURL with the session of token at the Compute server at address.
	FetchPage(ctx context.Context, address, token, pageURL string) (web.Page, error)
}
