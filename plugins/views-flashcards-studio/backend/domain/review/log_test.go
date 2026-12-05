package review_test

import (
	"bytes"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

func parseTime(t *testing.T, s string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// Each of the four ratings is written as its name, which is the form used in
// log lines and in any output read by a user.
func TestRating_StringReturnsName(t *testing.T) {
	for _, one := range []struct {
		r    review.Rating
		want string
	}{
		{review.Again, "again"},
		{review.Hard, "hard"},
		{review.Good, "good"},
		{review.Easy, "easy"},
		{0, "unknown"},
		{review.Easy + 1, "unknown"},
	} {
		if got := one.r.String(); got != one.want {
			t.Errorf("%d is said as %q, want %q", one.r, got, one.want)
		}
	}
}

// Only the four are ratings. Any other number in a file is an uninterpretable
// line and is skipped.
func TestOnlyTheFourAreRatings(t *testing.T) {
	for _, r := range []review.Rating{
		review.Again, review.Hard, review.Good, review.Easy,
	} {
		if !r.IsValid() {
			t.Errorf("%s is not one of the four", r)
		}
	}
	for _, r := range []review.Rating{0, review.Easy + 1, 255} {
		if r.IsValid() {
			t.Errorf("%d passed as one of the four", r)
		}
	}
}

func makeJumbledHistory() []review.Answer {
	pos := time.Date(2026, 8, 29, 9, 0, 0, 0, time.UTC)
	one := review.Answer{
		ID: "b", ReviewCard: review.CardID{Card: "k7m2xq9fzp", Template: "Say it"},
		At: pos.Add(time.Minute), Rating: review.Good, Took: 4 * time.Second,
	}
	two := review.Answer{
		ID: "a", ReviewCard: review.CardID{Card: "k7m2xq9fzp", Template: "Say it"},
		At: pos, Rating: review.Again, Took: 9 * time.Second,
	}
	three := review.Answer{
		ID: "c", ReviewCard: review.CardID{Card: "zpqrstvwxy", Template: "Say it"},
		At: pos.Add(2 * time.Minute), Rating: review.Hard, Took: 6 * time.Second,
	}
	back := review.Answer{
		ID: "d", Undoes: "c", At: pos.Add(3 * time.Minute),
	}
	return []review.Answer{one, two, three, back, one}
}

// A history put in order once is the history each of the four questions was
// putting in order for itself.
func TestOrderAnswers_SingleOrderingServesAllQueries(t *testing.T) {
	answers := makeJumbledHistory()
	day := review.Day{Starts: review.DayStartTime, In: time.UTC}
	named := day.GetName(answers[0].At)
	underMap := map[review.CardID]string{
		{Card: "k7m2xq9fzp", Template: "Say it"}: "Sanskrit.md",
		{Card: "zpqrstvwxy", Template: "Say it"}: "Sanskrit.md",
	}

	provided := review.SortAnswers(answers)
	if len(provided) != 2 {
		t.Fatalf("the history came to %d answers, want 2", len(provided))
	}

	for path, want := range review.GetSpentUnder(day, named, answers, underMap, nil) {
		if got := provided.GetSpentUnder(day, named, underMap, nil)[path]; got != want {
			t.Errorf("%s spent %+v, want %+v", path, got, want)
		}
	}
	for reviewCard, want := range review.GetReviewed(day, named, answers) {
		if got := provided.GetReviewed(day, named)[reviewCard]; got != want {
			t.Errorf("%+v was reviewed %v, want %v", reviewCard, got, want)
		}
	}
}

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
		answers, skipped := review.Read([]byte(raw))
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

		raw, err := review.Write(want)
		if err != nil {
			t.Fatalf("%+v could not be written: %v", want, err)
		}
		if n := bytes.Count(raw, []byte("\n")); n != 1 || raw[len(raw)-1] != '\n' {
			t.Fatalf("%+v was written as %q, which is not one line", want, raw)
		}

		answers, skipped := review.Read(raw)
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
