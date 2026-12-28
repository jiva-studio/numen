// Package recordingsound opens a recording as one channel at the rate the recognizer reads.
package recordingsound

import (
	"errors"
	"io"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/resample"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/sound"
)

// Recording is an open recording. It keeps one second of its sound in memory.
type Recording struct {
	source    *sound.Stream
	converter *resample.Stream
	block     []float32
	hasEnded  bool
}

// Open reads the header of the recording.
func Open(raw []byte) (*Recording, error) {
	source, err := sound.Open(raw)
	if err != nil {
		return nil, err
	}
	return &Recording{
		source: source, converter: resample.NewStream(source.GetRate(), speech.SampleRate),
		block: make([]float32, source.GetRate()), hasEnded: false,
	}, nil
}

// GetDuration returns the length the header gives, in milliseconds, or zero where it gives none.
func (r *Recording) GetDuration() int { return r.source.GetDuration() }

// Read returns the next sound, about a second, and io.EOF after the last.
func (r *Recording) Read() ([]float32, error) {
	if r.hasEnded {
		return nil, io.EOF
	}
	count, err := r.source.Read(r.block)
	if errors.Is(err, io.EOF) {
		r.hasEnded = true
		return r.converter.Finish(), nil
	}
	if err != nil {
		return nil, err
	}
	return r.converter.Write(r.block[:count]), nil
}
