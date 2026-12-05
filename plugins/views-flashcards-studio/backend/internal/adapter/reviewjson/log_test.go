package reviewjson_test

import (
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/reviewjson"
)

func parseTime(t *testing.T, s string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// An answer written down and read back is the answer that was given.
func TestAnAnswerReachesBackAsItWasSaved(t *testing.T) {
	provided := review.Answer{
		ID:         "01K3ZQ7X2M9QRSTVWXYZ012345",
		ReviewCard: review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"},
		At:         parseTime(t, "2026-08-29T09:12:33.412Z"),
		Rating:     review.Good,
		Took:       4210 * time.Millisecond,
	}

	raw, err := reviewjson.Codec{}.WriteAnswer(provided)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Errorf("a line ends with a newline, and this one is %q", raw)
	}

	back, skipped := reviewjson.Codec{}.ReadAnswers(raw)
	if skipped != 0 {
		t.Errorf("skipped %d of one good line", skipped)
	}
	if len(back) != 1 || back[0] != provided {
		t.Errorf("read back %+v, want %+v", back, provided)
	}
}

// An answer taking another back names it and carries no card of its own.
func TestAnAnswerTakenBackNamesTheOneItConsumesBack(t *testing.T) {
	raw, err := reviewjson.Codec{}.WriteAnswer(review.Answer{
		ID:     "01K3ZQ7X8B0CDEFGHJKMNPQRST",
		At:     parseTime(t, "2026-08-29T09:12:41.006Z"),
		Undoes: "01K3ZQ7X2M9QRSTVWXYZ012345",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"card"`) || strings.Contains(string(raw), `"rating"`) {
		t.Errorf("a line taking an answer back carries no card: %s", raw)
	}

	back, _ := reviewjson.Codec{}.ReadAnswers(raw)
	if len(back) != 1 || !back[0].IsUndo() || back[0].Undoes != "01K3ZQ7X2M9QRSTVWXYZ012345" {
		t.Errorf("read back %+v", back)
	}
}

// A run that stopped partway leaves a line that did not land whole. What
// follows the last newline is left out, and everything before it is read.
func TestALineThatDidNotLandWholeIsLeftOut(t *testing.T) {
	whole, err := reviewjson.Codec{}.WriteAnswer(review.Answer{
		ID:         "01K3ZQ7X2M9QRSTVWXYZ012345",
		ReviewCard: review.CardID{Card: "k7m2xq9fzp", Template: "Recognize"},
		At:         parseTime(t, "2026-08-29T09:12:33.412Z"),
		Rating:     review.Good,
	})
	if err != nil {
		t.Fatal(err)
	}
	divided := append(append([]byte(nil), whole...), []byte(`{"v":1,"id":"01K3ZQ7`)...)

	back, skipped := reviewjson.Codec{}.ReadAnswers(divided)
	if len(back) != 1 {
		t.Errorf("read %d answers, want the one that landed", len(back))
	}
	if skipped != 1 {
		t.Errorf("counted %d lines it could not act on, want 1", skipped)
	}
}

// A line that cannot be interpreted is skipped and counted, and the rest of the file is read.
func TestAnUnactionableLineIsCounted(t *testing.T) {
	good := `{"v":1,"id":"01K3ZQ7X2M9QRSTVWXYZ012345","card":"k7m2xq9fzp","template":"Recognize","at":"2026-08-29T09:12:33.412Z","rating":3}`
	for name, line := range map[string]string{
		"not json at all":         `this is not a line`,
		"a version to come":       `{"v":2,"id":"01K","card":"k7m2xq9fzp","template":"F","at":"2026-08-29T09:12:33.412Z","rating":3}`,
		"no identifier":           `{"v":1,"card":"k7m2xq9fzp","template":"F","at":"2026-08-29T09:12:33.412Z","rating":3}`,
		"a rating out of range":   `{"v":1,"id":"01K","card":"k7m2xq9fzp","template":"F","at":"2026-08-29T09:12:33.412Z","rating":9}`,
		"no template":             `{"v":1,"id":"01K","card":"k7m2xq9fzp","at":"2026-08-29T09:12:33.412Z","rating":3}`,
		"an instant nobody wrote": `{"v":1,"id":"01K","card":"k7m2xq9fzp","template":"F","at":"the other day","rating":3}`,
	} {
		t.Run(name, func(t *testing.T) {
			back, skipped := reviewjson.Codec{}.ReadAnswers([]byte(line + "\n" + good + "\n"))
			if len(back) != 1 {
				t.Errorf("read %d answers, want the one good line", len(back))
			}
			if skipped != 1 {
				t.Errorf("counted %d, want 1", skipped)
			}
		})
	}
}

// The log file is text in the user's folder and is copied between machines,
// so a timestamp with a UTC offset is read as the instant it denotes.
func TestAnInstantIsReadWithWhateverOffsetItCarries(t *testing.T) {
	line := `{"v":1,"id":"01K","card":"k7m2xq9fzp","template":"F",` +
		`"at":"2026-08-29T11:12:33.412+02:00","rating":3}`

	back, skipped := reviewjson.Codec{}.ReadAnswers([]byte(line + "\n"))
	if len(back) != 1 || skipped != 0 {
		t.Fatalf("read %d answers and skipped %d", len(back), skipped)
	}
	if want := parseTime(t, "2026-08-29T09:12:33.412Z"); !back[0].At.Equal(want) {
		t.Errorf("read %v, want the same instant as %v", back[0].At, want)
	}
}

// A file with nothing in it is a run that answered nothing, and blank lines are
// no line at all.
func TestAnEmptyLogReadsAsNothing(t *testing.T) {
	for name, raw := range map[string]string{
		"nothing":     "",
		"one newline": "\n",
		"blank lines": "\n\n\n",
		"spaces":      "   \n",
	} {
		t.Run(name, func(t *testing.T) {
			back, skipped := reviewjson.Codec{}.ReadAnswers([]byte(raw))
			if len(back) != 0 || skipped != 0 {
				t.Errorf("read %d answers and skipped %d, want none of either", len(back), skipped)
			}
		})
	}
}
