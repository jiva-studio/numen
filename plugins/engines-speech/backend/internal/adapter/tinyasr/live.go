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

// Push adds sound and returns the phrase that changed, if any.
func (l Live) Push(sound []float32) ([]speech.Phrase, error) {
	return l.readPhrases(func(text *unsafe.Pointer) int32 {
		return l.push(l.handle, unsafe.SliceData(sound), uintptr(len(sound)), text)
	})
}

// Finish ends the sound and returns the last phrase, if any.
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

// getPhrases joins the events of one push into one phrase: the words that became final and the text still open after
// them, or the open text alone.
func getPhrases(events []event) []speech.Phrase {
	if len(events) == 0 {
		return nil
	}
	var final, open []word
	for _, one := range events {
		final = append(final, one.Final...)
		open = one.Open
	}
	if len(final) == 0 {
		return []speech.Phrase{{Text: joinWords(open), IsFinal: false, OpenText: ""}}
	}
	return []speech.Phrase{{Text: joinWords(final), IsFinal: true, OpenText: joinWords(open)}}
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
