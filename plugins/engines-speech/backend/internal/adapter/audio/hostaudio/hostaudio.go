// Package hostaudio reads the audio sessions of the core through the host, as one channel at the rate the recognizer
// reads.
package hostaudio

import (
	"context"
	"errors"
	"io"
	"mime"
	"strconv"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/audio"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/resample"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/sound"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/dictate"
)

const (
	rawMediaType = "audio/x-raw"
	rawFormat    = "S16LE"
	sampleBytes  = 2
	// maxRate is the highest rate a microphone records at.
	maxRate = 192000
	// maxChannels is more than a microphone has.
	maxChannels = 8
)

// Source is the audio sessions of the core, read through the host.
type Source struct {
	client *audio.Client
}

// New returns the sessions read through the client.
func New(client *audio.Client) *Source { return &Source{client: client} }

// ReadAudio opens the session for reading.
func (s *Source) ReadAudio(ctx context.Context, sourceID string) (dictate.Sound, error) {
	stream, err := s.client.ReadAudio(ctx, sourceID)
	if err != nil {
		return nil, getReadError(ctx, err)
	}
	return &session{stream: stream, channels: 0, converter: nil, rest: nil, hasEnded: false}, nil
}

// session converts the chunks of one session. rest is the bytes of the last chunk that are no whole moment.
type session struct {
	stream    *audio.Stream
	channels  int
	converter *resample.Stream
	rest      []byte
	hasEnded  bool
}

func (s *session) Read(ctx context.Context) ([]float32, error) {
	if s.hasEnded {
		return nil, io.EOF
	}
	if !s.stream.Next() {
		if err := s.stream.Err(); err != nil {
			return nil, getReadError(ctx, err)
		}
		s.hasEnded = true
		if s.converter == nil {
			return nil, io.EOF
		}
		return s.converter.Finish(), nil
	}
	chunk := s.stream.Chunk()
	if s.converter == nil {
		rate, channels, err := parseFormat(chunk.Format)
		if err != nil {
			return nil, err
		}
		s.channels, s.converter = channels, resample.NewStream(rate, speech.SampleRate)
	}
	s.rest = append(s.rest, chunk.Data...)
	moments := len(s.rest) / (sampleBytes * s.channels)
	samples := sound.MixInt16(s.rest, moments, s.channels)
	s.rest = append(s.rest[:0], s.rest[moments*sampleBytes*s.channels:]...)
	return s.converter.Write(samples), nil
}

func (s *session) Close() error { return s.stream.Close() }

func parseFormat(format string) (rate, channels int, err error) {
	mediaType, parameters, err := mime.ParseMediaType(format)
	if err != nil {
		return 0, 0, errors.Join(dictate.ErrUnsupportedFormat, err)
	}
	rate, rateErr := strconv.Atoi(parameters["rate"])
	channels, channelsErr := strconv.Atoi(parameters["channels"])
	if err := errors.Join(rateErr, channelsErr); err != nil {
		return 0, 0, errors.Join(dictate.ErrUnsupportedFormat, err)
	}
	if mediaType != rawMediaType || parameters["format"] != rawFormat || rate < 1 || rate > maxRate || channels < 1 || channels > maxChannels {
		return 0, 0, dictate.ErrUnsupportedFormat
	}
	return rate, channels, nil
}

func getReadError(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return errors.Join(ctxErr, err)
	}
	if errors.Is(err, audio.ErrNoSession) || errors.Is(err, audio.ErrNotRouted) {
		return errors.Join(dictate.ErrNoAudio, err)
	}
	return err
}
