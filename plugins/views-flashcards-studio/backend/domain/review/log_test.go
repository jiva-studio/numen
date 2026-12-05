package review_test

import (
	"strings"
	"testing"
	"time"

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
