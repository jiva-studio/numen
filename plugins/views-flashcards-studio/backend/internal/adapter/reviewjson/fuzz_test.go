package reviewjson_test

import (
	"bytes"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
)

func getLogSeeds() []string {
	return []string{
		`{"v":1,"id":"a","card":"0123456789","template":"Word","at":"2026-01-01T00:00:00.000Z","rating":3,"ms":1200}` + "\n",
		`{"v":1,"id":"b","at":"2026-01-01T00:00:01.000Z","undo":"a"}` + "\n",
		`{"v":1,"id":"a","card":"c","template":"f","at":"2026-01-01T00:00:00.000Z","rating":3}` + "\n" + `{"v":1,"id":"b","car`,
		`{"v":2,"id":"a","card":"c","template":"f","at":"2026-01-01T00:00:00.000Z","rating":3}` + "\n",
		`{"v":1,"id":"a","card":"c","at":"2026-01-01T00:00:00.000Z","rating":3}` + "\n",
		`{"v":1,"id":"a","card":"c","template":"f","at":"2026-01-01T00:00:00.000Z","rating":9}` + "\n",
		`{"v":1,"id":"a","card":"c","template":"f","at":"2026-01-01T03:00:00.000+03:00","rating":3}` + "\n",
		"\n\n\n",
		"[]\n",
		"\x00\xff\xfe\n",
		"",
	}
}

// No line is dropped without being counted: every line of a log is either an answer read from
// it or a line counted as skipped. The bytes are untrusted input, since the log is appended to by
// a process that may stop at any moment and copied by software that does not know its format.
func FuzzReadLog(f *testing.F) {
	for _, seed := range getLogSeeds() {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		answers, skipped := reviewjson.Codec{}.ReadAnswers([]byte(raw))
		if target := lines(raw); len(answers)+skipped != target {
			t.Fatalf("%q holds %d lines and was read as %d answers and %d skipped",
				raw, target, len(answers), skipped)
		}
		for _, a := range answers {
			if a.ID == "" {
				t.Fatalf("%q was read as an answer of no identifier", raw)
			}
			if a.IsUndo() {
				continue
			}
			if a.ReviewCard.Card == "" || a.ReviewCard.Template == "" || !a.Rating.IsValid() {
				t.Fatalf("%q was read as %+v, which answers nothing", raw, a)
			}
		}
	})
}

func lines(raw string) int {
	lastNewline := strings.LastIndex(raw, "\n")
	if lastNewline < 0 {
		if strings.TrimSpace(raw) == "" {
			return 0
		}
		return 1
	}
	target := 0
	if lastNewline+1 < len(raw) {
		target++
	}
	for line := range strings.SplitSeq(raw[:lastNewline], "\n") {
		if strings.TrimSpace(line) != "" {
			target++
		}
	}
	return target
}

// An answer written to the log is returned as itself. The file is the history a
// schedule is replayed from, so what is written has to survive being read.
func FuzzWriteAnswer(f *testing.F) {
	f.Add("a", "0123456789", "Word", int64(1767225600000), uint8(3), int64(1200), "")
	f.Add("b", "", "", int64(0), uint8(0), int64(0), "a")
	f.Add("", "c", "f", int64(-62135596800000), uint8(1), int64(-1), "")
	f.Add("«»\x00", "карточка", "文字", int64(253402300799000), uint8(4), int64(1), "")

	f.Fuzz(func(t *testing.T, id, card, reviewCard string, ms int64, rating uint8, took int64, undoes string) {
		// A stamp is written as four digits of year and read back as RFC 3339,
		// so an instant outside the years a stamp can spell is not one a log
		// carries.
		pos := time.UnixMilli(ms).UTC()
		if pos.Year() < 1 || pos.Year() > 9999 {
			return
		}
		// JSON is text, and a string that is not UTF-8 is written as the
		// replacement character and is returned as something else. A mark is
		// Crockford base32 and an identifier is minted here, so nothing this
		// application writes carries one; a template's name comes off a card model's
		// heading and could.
		for _, response := range []string{id, card, reviewCard, undoes} {
			if !utf8.ValidString(response) {
				return
			}
		}

		want := review.Answer{ID: id, At: pos, Undoes: undoes}
		if undoes == "" {
			want.ReviewCard = review.CardID{Card: card, Template: reviewCard}
			want.Rating = review.Rating(rating)
			want.Took = time.Duration(took) * time.Millisecond
		}

		raw, err := reviewjson.Codec{}.WriteAnswer(want)
		if err != nil {
			t.Fatalf("%+v could not be written: %v", want, err)
		}
		if n := bytes.Count(raw, []byte("\n")); n != 1 || raw[len(raw)-1] != '\n' {
			t.Fatalf("%+v was written as %q, which is not one line", want, raw)
		}

		answers, skipped := reviewjson.Codec{}.ReadAnswers(raw)
		// A line the reader rejects is one the writer cannot have produced: it has no
		// identifier, or it has a rating that is not one of the four.
		shouldFail := want.ID == "" ||
			(!want.IsUndo() && (want.ReviewCard.Card == "" ||
				want.ReviewCard.Template == "" || !want.Rating.IsValid()))
		if shouldFail {
			if len(answers) != 0 || skipped != 1 {
				t.Fatalf("%+v was read back as %d answers and %d skipped",
					want, len(answers), skipped)
			}
			return
		}
		if len(answers) != 1 || skipped != 0 {
			t.Fatalf("%+v was written as %q and read back as %d answers and %d skipped",
				want, raw, len(answers), skipped)
		}
		if got := answers[0]; !got.At.Equal(want.At) ||
			got.ID != want.ID || got.ReviewCard != want.ReviewCard ||
			got.Rating != want.Rating || got.Took != want.Took ||
			got.Undoes != want.Undoes {
			t.Fatalf("%+v was written as %q and came back as %+v", want, raw, got)
		}
	})
}
