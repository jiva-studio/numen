package tinyasr

import (
	"strings"
	"unsafe"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
)

type word struct {
	Text     string  `json:"text"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
	IsJoined bool    `json:"isJoined"`
}

type event struct {
	Final []word `json:"final"`
	Open  []word `json:"open"`
}

type piece struct {
	Words []word  `json:"words"`
	End   float64 `json:"end"`
}

// Live is the recognition of sound that is still coming.
type Live struct {
	*recognition
	push   func(handle unsafe.Pointer, sound *float32, count uintptr, text *unsafe.Pointer) int32
	finish func(handle unsafe.Pointer, text *unsafe.Pointer) int32
}

// Push adds sound and returns the phrases that changed: the final ones in order, then the text that may still change.
func (l Live) Push(sound []float32) ([]speech.Phrase, error) {
	return l.readPhrases(func(text *unsafe.Pointer) int32 {
		return l.push(l.handle, unsafe.SliceData(sound), uintptr(len(sound)), text)
	})
}

// Finish ends the sound and returns the last phrases.
func (l Live) Finish() ([]speech.Phrase, error) {
	return l.readPhrases(func(text *unsafe.Pointer) int32 { return l.finish(l.handle, text) })
}

func (l Live) readPhrases(call func(text *unsafe.Pointer) int32) ([]speech.Phrase, error) {
	text, err := l.call(call)
	if err != nil || text == "" {
		return nil, err
	}
	var events []event
	if err := parseResult(text, &events); err != nil {
		return nil, err
	}
	return getPhrases(events), nil
}

func getPhrases(events []event) []speech.Phrase {
	var phrases []speech.Phrase
	var open *speech.Phrase
	for _, one := range events {
		if len(one.Final) > 0 {
			phrases = append(phrases, speech.Phrase{Text: joinWords(one.Final), IsFinal: true})
			open = nil
			continue
		}
		open = &speech.Phrase{Text: joinWords(one.Open), IsFinal: false}
	}
	if open != nil {
		phrases = append(phrases, *open)
	}
	return phrases
}

func joinWords(words []word) string {
	var text strings.Builder
	for _, one := range words {
		if text.Len() > 0 && !one.IsJoined {
			text.WriteByte(' ')
		}
		text.WriteString(one.Text)
	}
	return text.String()
}
