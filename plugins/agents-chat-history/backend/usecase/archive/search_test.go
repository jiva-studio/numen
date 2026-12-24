package archive_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

func findChats(t *testing.T, a *archive.Archive, query archive.Search) []archive.Hit {
	t.Helper()
	hits, err := archive.SearchChats(t.Context(), a, query)
	if err != nil {
		t.Fatal(err)
	}
	return hits
}

func TestSearchMatchesTitlesAndMessagesInTheSelectedChat(t *testing.T) {
	a, _, clock := createArchive()
	begin(t, a, createQuestion())
	if err := a.FinishTurn(t.Context(), archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Text: "WOLVES follow the trail.", Status: conversation.Completed}); err != nil {
		t.Fatal(err)
	}
	clock.Advance(time.Hour)
	other := createQuestion()
	other.ChatID = otherID
	other.Text = "Tracks"
	begin(t, a, other)
	if err := a.Rename(t.Context(), otherID, "Wolves at dusk"); err != nil {
		t.Fatal(err)
	}
	hits := findChats(t, a, archive.Search{Query: " wolves "})
	if len(hits) != 4 || hits[0].ChatID != otherID || hits[0].MessageID != "" || hits[0].Excerpt != "Tracks" ||
		hits[1].ChatID != chatID || hits[1].MessageID != "" || hits[2].MessageID != answerID ||
		hits[2].Excerpt != "WOLVES follow the trail." || hits[3].MessageID != questionID {
		t.Fatalf("matches: %+v", hits)
	}
	only := findChats(t, a, archive.Search{Query: "WoLvEs", ChatID: otherID})
	if len(only) != 1 || only[0] != hits[0] {
		t.Fatalf("scoped matches: %+v", only)
	}
	if err := a.Delete(t.Context(), otherID); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.SearchChats(t.Context(), a, archive.Search{Query: "wolves", ChatID: otherID}); !errors.Is(err, conversation.ErrMissing) {
		t.Fatalf("deleted chat: %v", err)
	}
}

func TestSearchFindsTheFirstMatchAcrossAnAnswerBoundary(t *testing.T) {
	a, store, clock := createArchive()
	begin(t, a, createQuestion())
	text := strings.Repeat("x", 64*1024-2) + "ВоЛк" + strings.Repeat("🐾", 80) + "волк"
	if err := a.AppendOutput(t.Context(), archive.Output{ChatID: chatID, RunID: runID, Sequence: 1, Text: text}); err != nil {
		t.Fatal(err)
	}
	reopened := archive.New("writing", records.New(store), clock)
	hits := findChats(t, reopened, archive.Search{Query: "ВОЛК"})
	if len(hits) != 1 || hits[0].MessageID != answerID || !strings.Contains(hits[0].Excerpt, "ВоЛк🐾") ||
		!utf8.ValidString(hits[0].Excerpt) || utf8.RuneCountInString(hits[0].Excerpt) > 256 {
		t.Fatalf("boundary matches: %+v", hits)
	}
}

func TestSearchStopsAtTheResultLimitOnlyAfterFindingHasMatch(t *testing.T) {
	a, _, _ := createArchive()
	for i := range 60 {
		start := createQuestion()
		start.ChatID = fmt.Sprintf("00000000-0000-4000-8000-%012d", i+1)
		begin(t, a, start)
	}
	hits := findChats(t, a, archive.Search{Query: "wolves"})
	if len(hits) != 50 || hits[0].ChatID != chatID || hits[1].MessageID != questionID ||
		hits[49].ChatID != "00000000-0000-4000-8000-000000000025" {
		t.Fatalf("unexpected order or limit: %+v", hits)
	}
	last := findChats(t, a, archive.Search{Query: "wolves", ChatID: "00000000-0000-4000-8000-000000000060"})
	if len(last) != 2 {
		t.Fatalf("older chat: %+v", last)
	}
}

func TestSearchDoesNotReportAnIncompleteScanAsAnEmptyResult(t *testing.T) {
	a, store, _ := createArchive()
	begin(t, a, createQuestion())
	files, err := store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	failure := errors.New("read failed")
	for _, file := range files {
		if strings.HasPrefix(file.Name, "turn-") {
			store.Refuse(file.Name, failure)
		}
	}
	if hits, err := archive.SearchChats(t.Context(), a, archive.Search{Query: "wolves"}); !errors.Is(err, failure) || len(hits) > 0 {
		t.Fatalf("partial result: %+v, %v", hits, err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := archive.SearchChats(canceled, a, archive.Search{Query: "wolves"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, query := range []archive.Search{{Query: "wolves", ChatID: "../../vault"}, {Query: strings.Repeat("🐾", 129)}} {
		if _, err := archive.SearchChats(t.Context(), a, query); !errors.Is(err, conversation.ErrInvalid) {
			t.Fatalf("invalid search: %v", err)
		}
	}
	if hits := findChats(t, a, archive.Search{Query: "   "}); hits == nil || len(hits) != 0 {
		t.Fatalf("blank query: %+v", hits)
	}
}
