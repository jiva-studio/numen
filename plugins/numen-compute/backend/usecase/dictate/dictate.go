// Package dictate recognizes the speech of an audio session of the core on the Compute server while the session is
// written, with the session of this device.
package dictate

import (
	"context"
	"errors"
	"io"
	"sync/atomic"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/speechlanguage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/usage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

// Deps are what the dictation needs. GetLanguage returns the language of a request that names none.
type Deps struct {
	Sessions    ports.AccessSessions
	Audio       ports.AudioSource
	Listener    ports.Listener
	Usage       Usage
	Limits      Limits
	GetLanguage func() string
}

// Usage reads the usage of the allowance of the account.
type Usage interface {
	GetUsage(ctx context.Context) (usage.Usage, error)
}

// Limits keeps the notice of the limit by the outcome of a call the server answered or refused.
type Limits interface {
	Update(ctx context.Context, err error)
}

// Dictate streams the sound of a session to the Compute server and its text back. Each recognition goes to the server
// address its session was opened for. A recognition the server refused the token of is opened once more after a new
// sign-in.
type Dictate struct {
	deps Deps
}

// New returns the dictation over the dependencies.
func New(deps Deps) *Dictate {
	return &Dictate{deps: deps}
}

// Dictate sends the text of the speech of the session to send as the server recognizes it, and returns once the
// session is closed and the server has sent the text of all of it. A session closed before any sound is no speech. A
// limit reached while the session is written is session.LimitReachedError until the allowance resets, or with no time
// where the usage could not be read. A language the server does not recognize is speechlanguage.ErrUnsupported.
func (u *Dictate) Dictate(parent context.Context, request dictation.Request, send func(dictation.Transcript) error) error {
	if request.Language == "" {
		request.Language = u.deps.GetLanguage()
	}
	language, err := speechlanguage.GetCode(request.Language)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	sound, err := u.deps.Audio.ReadAudio(ctx, request.SourceID)
	if err != nil {
		return err
	}
	defer closeQuietly(sound)
	first, err := sound.Read(ctx)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err != nil {
		return err
	}
	listening, err := u.openListen(ctx, dictation.Stream{Format: first.Format, Language: language})
	u.deps.Limits.Update(ctx, err)
	if err != nil {
		return err
	}
	defer closeQuietly(listening)
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="the dictation reads the one outcome of the sending in every path and the buffer size changes only how long the sender waits"
	sent := make(chan error, 1)
	var isRead atomic.Bool
	go func() {
		err := sendSound(ctx, listening, first, sound, &isRead)
		if err != nil {
			cancel()
		}
		sent <- err
	}()
	received := receiveText(ctx, listening, send)
	if received != nil || !isRead.Load() {
		// A server that closes before the session is read to its end ends the sending, which would wait for sound.
		cancel()
	}
	return u.reportLimit(parent, getOutcome(parent, received, <-sent))
}

func (u *Dictate) reportLimit(ctx context.Context, outcome error) error {
	limit, isLimit := errors.AsType[session.LimitReachedError](outcome)
	if !isLimit {
		return outcome
	}
	current, err := u.deps.Usage.GetUsage(ctx)
	if err != nil {
		return errors.Join(limit, err)
	}
	limit.Until = current.ResetsAt
	u.deps.Limits.Update(ctx, limit)
	return limit
}

func getOutcome(parent context.Context, received, soundErr error) error {
	switch {
	case parent.Err() != nil:
		return parent.Err()
	case received != nil && !errors.Is(received, context.Canceled):
		return received
	case received == nil && soundErr != nil:
		return errors.Join(dictation.ErrEndedEarly, soundErr)
	}
	return soundErr
}

func (u *Dictate) openListen(ctx context.Context, stream dictation.Stream) (ports.ListenStream, error) {
	access, err := u.deps.Sessions.GetAccess(ctx)
	if err != nil {
		return nil, err
	}
	listening, err := u.deps.Listener.OpenListen(ctx, access.Addresses.Server, access.Token, stream)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return listening, err
	}
	if err := u.deps.Sessions.Refresh(ctx, access.Token); err != nil {
		return nil, err
	}
	if access, err = u.deps.Sessions.GetAccess(ctx); err != nil {
		return nil, err
	}
	return u.deps.Listener.OpenListen(ctx, access.Addresses.Server, access.Token, stream)
}

func sendSound(ctx context.Context, listening ports.ListenStream, first dictation.Chunk, sound ports.AudioStream, isRead *atomic.Bool) error {
	for chunk := first; ; {
		if err := listening.Send(ctx, chunk.Data); err != nil {
			return err
		}
		next, err := sound.Read(ctx)
		if errors.Is(err, io.EOF) {
			isRead.Store(true)
			return listening.Finish(ctx)
		}
		if err != nil {
			return err
		}
		chunk = next
	}
}

func receiveText(ctx context.Context, listening ports.ListenStream, send func(dictation.Transcript) error) error {
	for {
		heard, err := listening.Receive(ctx)
		_, isLimit := errors.AsType[session.LimitReachedError](err)
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case isLimit:
			// The server that closes at the limit fails the sending too, which cancels ctx.
			return err
		case err != nil && ctx.Err() != nil:
			return ctx.Err()
		case err != nil:
			return err
		}
		if err := send(heard); err != nil {
			return err
		}
	}
}

func closeQuietly(closer io.Closer) {
	// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="both branches end the function with nothing returned"
	if err := closer.Close(); err != nil {
		return
	}
}
