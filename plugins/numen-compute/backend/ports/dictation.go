package ports

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
)

// AudioSource is the audio sessions of the core.
type AudioSource interface {
	// ReadAudio opens the session for reading. A session the core does not give is dictation.ErrNoAudio.
	ReadAudio(ctx context.Context, sourceID string) (AudioStream, error)
}

// AudioStream is the sound of one session as it is written.
type AudioStream interface {
	// Read returns the next chunk, io.EOF once the session is closed and read, or dictation.ErrNoAudio.
	Read(ctx context.Context) (dictation.Chunk, error)
	Close() error
}

// Listener is the speech recognition of the Compute server. Opening fails with session.ErrUnauthenticated,
// session.ErrUnreachable, session.ErrInsecureAddress or session.LimitReachedError.
type Listener interface {
	// OpenListen opens the recognition of stream with the session of token at the Compute server at address.
	OpenListen(ctx context.Context, address, token string, stream dictation.Stream) (ListenStream, error)
}

// ListenStream is one open recognition: sound goes up, text comes down.
type ListenStream interface {
	// Send sends a chunk of sound.
	Send(ctx context.Context, chunk []byte) error
	// Finish tells the server the sound has ended; it sends the rest of the text and closes.
	Finish(ctx context.Context) error
	// Receive returns the next text, io.EOF once the server has closed after Finish, session.LimitReachedError with no
	// time once the server has closed at the limit of the account, or session.ErrUnreachable.
	Receive(ctx context.Context) (dictation.Transcript, error)
	Close() error
}
