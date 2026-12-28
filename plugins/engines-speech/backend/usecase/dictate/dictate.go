// Package dictate recognizes the speech of an audio session of the core on this device while the session is written.
package dictate

import (
	"context"
	"errors"
	"io"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

var (
	// ErrNoAudio is a session the host gives no sound for.
	ErrNoAudio = errors.New("the host gives no sound for the dictation")
	// ErrUnsupportedFormat is a session in a format other than raw samples of 16 bits.
	ErrUnsupportedFormat = errors.New("the dictation is in no format this plugin reads")
)

// Models opens the models of the languages.
type Models interface {
	// Use returns the model of the language and the function that ends its use.
	Use(ctx context.Context, spoken language.Language) (ports.Recognizer, func(), error)
}

// Audio reads the audio sessions of the core.
type Audio interface {
	ReadAudio(ctx context.Context, sourceID string) (Sound, error)
}

// Sound is one audio session, one channel at speech.SampleRate.
type Sound interface {
	// Read returns the next sound, and io.EOF once the session is closed and read.
	Read(ctx context.Context) ([]float32, error)
	Close() error
}

// Dictate recognizes dictations.
type Dictate struct {
	models   Models
	audio    Audio
	priority ports.Priority
}

// New returns the dictations over the models, the sessions of the core and the recordings that wait for them.
func New(models Models, audio Audio, priority ports.Priority) *Dictate {
	return &Dictate{models: models, audio: audio, priority: priority}
}

// Dictate sends the text of the speech of the session to send as it is recognized, and returns once the session is
// closed and all its text sent. No sound is read where the language or its model is missing.
func (d *Dictate) Dictate(ctx context.Context, sourceID, tag string, send func(speech.Phrase) error) (err error) {
	spoken, err := language.Find(tag)
	if err != nil {
		return err
	}
	endDictation := d.priority.StartDictation()
	defer endDictation()
	model, endUse, err := d.models.Use(ctx, spoken)
	if err != nil {
		return err
	}
	defer endUse()
	live, err := model.OpenLive(spoken.Code)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, live.Close()) }()
	sound, err := d.audio.ReadAudio(ctx, sourceID)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, sound.Close()) }()
	return recognize(ctx, live, sound, send)
}

func recognize(ctx context.Context, live ports.Live, sound Sound, send func(speech.Phrase) error) error {
	text := &shownText{send: send, isOpen: false}
	for {
		samples, err := sound.Read(ctx)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		phrases, err := live.Push(samples)
		if err := errors.Join(err, text.update(phrases)); err != nil {
			return err
		}
	}
	phrases, err := live.Finish()
	return errors.Join(err, text.update(phrases))
}

// shownText sends the phrases of a dictation. isOpen is whether the person sees text that is not final.
type shownText struct {
	send   func(speech.Phrase) error
	isOpen bool
}

func (s *shownText) update(phrases []speech.Phrase) error {
	for _, phrase := range phrases {
		if phrase.Text == "" && !s.isOpen {
			continue
		}
		if err := s.send(phrase); err != nil {
			return err
		}
		s.isOpen = phrase.OpenText != "" || !phrase.IsFinal && phrase.Text != ""
	}
	return nil
}
