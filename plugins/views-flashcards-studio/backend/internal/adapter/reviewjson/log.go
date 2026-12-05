// Package reviewjson writes and reads the files the plugin keeps of the review: the lines of the
// log of answers, and the caches of the counted days and of the schedules.
package reviewjson

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

// Version is the format version of one line. A build that reads a line of an unknown version skips
// it, because a partially understood answer counted into a schedule is worse than a skipped one.
const Version = 1

// Codec is the JSON form of the files of the review.
type Codec struct{}

// line is one line of a log, currently in the file.
type line struct {
	V        int    `json:"v"`
	ID       string `json:"id"`
	Card     string `json:"card,omitempty"`
	Template string `json:"template,omitempty"`
	At       string `json:"at"`
	Rating   uint8  `json:"rating,omitempty"`
	Ms       int64  `json:"ms,omitempty"`
	Undo     string `json:"undo,omitempty"`
}

// WriteAnswer encodes an answer as the bytes stored in a file, including the newline.
//
// A line is written whole or not at all, and the trailing newline marks it as
// complete: any content after the last newline in a file is a run that stopped
// partway.
func (Codec) WriteAnswer(a review.Answer) ([]byte, error) {
	l := line{
		V: Version, ID: a.ID, Card: "", Template: "", At: a.At.UTC().Format(review.TimestampLayout),
		Rating: 0, Ms: 0, Undo: "",
	}
	if a.IsUndo() {
		l.Undo = a.Undoes
	} else {
		l.Card, l.Template = a.ReviewCard.Card, a.ReviewCard.Template
		l.Rating = uint8(a.Rating)
		l.Ms = a.Took.Milliseconds()
	}
	raw, err := json.Marshal(l)
	// gomutants:disable-next-line BRANCH_IF reason="Marshaling log line with primitive fields cannot fail."
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// ReadAnswers returns the answers in one log file and the number of lines it could not use. It never
// fails: a log is appended to by a process that may stop at any moment and copied between
// machines by external tools, so an unreadable line is skipped and counted, and never prevents
// reading the rest of the history.
func (Codec) ReadAnswers(raw []byte) (answers []review.Answer, skipped int) {
	// Content after the last newline is a line that was not written whole.
	if lastNewline := bytes.LastIndexByte(raw, '\n'); lastNewline < 0 {
		return nil, countWholeLines(raw)
	} else if lastNewline+1 < len(raw) {
		skipped, raw = 1, raw[:lastNewline+1]
	}

	for one := range bytes.SplitSeq(raw, []byte("\n")) {
		if len(bytes.TrimSpace(one)) == 0 {
			continue
		}
		a, ok := readAnswer(one)
		if !ok {
			skipped++
			continue
		}
		answers = append(answers, a)
	}
	return answers, skipped
}

func countWholeLines(raw []byte) int {
	if len(bytes.TrimSpace(raw)) == 0 {
		return 0
	}
	return 1
}

func newNoAnswer() review.Answer {
	// gomutants:disable-next-line RETURN_ZERO reason="Struct literal already holds the zero Answer value."
	return review.Answer{
		ID: "", ReviewCard: review.CardID{Card: "", Template: ""}, At: time.Time{},
		Rating: 0, Took: 0, Undoes: "",
	}
}

func readAnswer(raw []byte) (review.Answer, bool) {
	var l line
	if err := json.Unmarshal(raw, &l); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="Helper newNoAnswer returns the zero Answer value."
		return newNoAnswer(), false
	}
	if l.V != Version || l.ID == "" {
		// gomutants:disable-next-line RETURN_ZERO reason="Helper newNoAnswer returns the zero Answer value."
		return newNoAnswer(), false
	}
	pos, err := review.ParseTimestamp(l.At)
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="Helper newNoAnswer returns the zero Answer value."
		return newNoAnswer(), false
	}
	if l.Undo != "" {
		return review.Answer{
			ID: l.ID, ReviewCard: review.CardID{Card: "", Template: ""}, At: pos,
			Rating: 0, Took: 0, Undoes: l.Undo,
		}, true
	}
	if l.Card == "" || l.Template == "" || !review.Rating(l.Rating).IsValid() {
		// gomutants:disable-next-line RETURN_ZERO reason="Helper newNoAnswer returns the zero Answer value."
		return newNoAnswer(), false
	}
	return review.Answer{
		ID:         l.ID,
		ReviewCard: review.CardID{Card: l.Card, Template: l.Template},
		At:         pos,
		Rating:     review.Rating(l.Rating),
		Took:       time.Duration(l.Ms) * time.Millisecond,
		Undoes:     "",
	}, true
}
