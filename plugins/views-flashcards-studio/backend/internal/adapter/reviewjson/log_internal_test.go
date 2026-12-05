package reviewjson

import (
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

func TestTheLineOfAnAnswerIsReadAndWrittenWithItsEdges(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	codec := Codec{}
	undoRaw, err := codec.WriteAnswer(review.Answer{ID: "u1", At: now, Undoes: "a1"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(undoRaw), `"r":`) || strings.Contains(string(undoRaw), `"ms":`) {
		t.Fatalf("expected zero Rating and Ms omitted on undo line, got %s", string(undoRaw))
	}
	if ans, skipped := codec.ReadAnswers([]byte("   ")); ans != nil || skipped != 0 {
		t.Fatalf("expected (nil, 0) for whitespace without newline, got (%v, %d)", ans, skipped)
	}
	if ans, skipped := codec.ReadAnswers([]byte("\n   ")); ans != nil || skipped != 1 {
		t.Fatalf("expected (nil, 1) for blank line before trailing whitespace, got (%v, %d)", ans, skipped)
	}
	if ans, skipped := codec.ReadAnswers([]byte("partial-line")); ans != nil || skipped != 1 {
		t.Fatalf("expected (nil, 1) for non-empty without newline, got (%v, %d)", ans, skipped)
	}
	if ans, skipped := codec.ReadAnswers([]byte{}); ans != nil || skipped != 0 {
		t.Fatalf("expected (nil, 0) for empty input, got (%v, %d)", ans, skipped)
	}
	validRaw, err := codec.WriteAnswer(review.Answer{
		ID:         "a1",
		ReviewCard: review.CardID{Card: "c1", Template: "T"},
		At:         now,
		Rating:     review.Good,
		Took:       time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ans, skipped := codec.ReadAnswers(validRaw[:len(validRaw)-1]); len(ans) != 0 || skipped != 1 {
		t.Fatalf("expected (0, 1) when trailing newline is missing on valid JSON, got len=%d skipped=%d", len(ans), skipped)
	}
	if ans, skipped := codec.ReadAnswers(append([]byte("\n"), validRaw...)); len(ans) != 1 || skipped != 0 {
		t.Fatalf("expected empty line skipped without incrementing skipped count, got len=%d skipped=%d", len(ans), skipped)
	}
	gotAns, gotSkip := codec.ReadAnswers(append([]byte("bad-json\n"), validRaw...))
	if len(gotAns) != 1 || gotSkip != 1 {
		t.Fatalf("expected 1 valid answer and 1 skipped after invalid line, got len=%d skipped=%d", len(gotAns), gotSkip)
	}
	if newNoAnswer() != (review.Answer{}) {
		t.Fatalf("expected zero Answer from newNoAnswer(), got %+v", newNoAnswer())
	}
	if a, ok := readAnswer([]byte("{bad")); ok || a != (review.Answer{}) {
		t.Fatalf("expected (zero, false) on bad JSON in readAnswer(), got (%+v, %v)", a, ok)
	}
	if a, ok := readAnswer([]byte(`{"v":1,"id":"1","at":"2026-06-10T12:00:00.000Z","undo":"u1",bad}`)); ok || a != (review.Answer{}) {
		t.Fatalf("expected (zero, false) on malformed JSON containing undo in readAnswer(), got (%+v, %v)", a, ok)
	}
	if a, ok := readAnswer([]byte(`{"v":1,"id":"1","at":"2026-06-10T12:00:00.000Z","card":"","template":"T","rating":3}`)); ok || a != (review.Answer{}) {
		t.Fatalf("expected (zero, false) when Card is empty in readAnswer(), got (%+v, %v)", a, ok)
	}

}
