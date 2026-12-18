// Package hostaudio reads the audio sessions of the core through the host.
package hostaudio

import (
	"context"
	"errors"
	"io"

	sdk "github.com/jiva-studio/numen/libs/plugin/sdk-go/audio"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
)

// Source is the audio sessions of the core, read through the host.
type Source struct {
	client *sdk.Client
}

// New returns the sessions read through the client.
func New(client *sdk.Client) *Source { return &Source{client: client} }

// ReadAudio opens the session for reading.
func (s *Source) ReadAudio(ctx context.Context, sourceID string) (ports.AudioStream, error) {
	stream, err := s.client.ReadAudio(ctx, sourceID)
	if err != nil {
		return nil, readError(ctx, err)
	}
	return &sound{stream: stream}, nil
}

type sound struct {
	stream *sdk.Stream
}

// Read returns the next chunk, io.EOF at the end of the session, or dictation.ErrNoAudio where the host gives no
// sound for it.
func (s *sound) Read(ctx context.Context) (dictation.Chunk, error) {
	if s.stream.Next() {
		chunk := s.stream.Chunk()
		return dictation.Chunk{Data: chunk.Data, Format: chunk.Format}, nil
	}
	if err := s.stream.Err(); err != nil {
		return dictation.Chunk{}, readError(ctx, err)
	}
	return dictation.Chunk{}, io.EOF
}

func (s *sound) Close() error { return s.stream.Close() }

func readError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return errors.Join(ctxErr, err)
	}
	if errors.Is(err, sdk.ErrNoSession) || errors.Is(err, sdk.ErrNotRouted) {
		return errors.Join(dictation.ErrNoAudio, err)
	}
	return err
}
