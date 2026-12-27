package service

import (
	"fmt"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

// The vault list shown to the user is built from the first message, and
// counting a vault reads every deck in it. The vaults therefore arrive with
// their name and location, with no count and no deck information.
func TestTheVaultsStandBeforeAnyOfThemIsCounted(t *testing.T) {
	handler, target := newAPI(t, getDeck(), getOtherVault())

	stream, err := newFlashcardsClient(t, handler).WatchCardsDue(
		t.Context(), &api.WatchCardsDueRequest{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stream.Close)
	if !stream.Receive() {
		t.Fatalf("overview stream empty: %v", stream.Err())
	}

	first := stream.Msg()
	if want := getReviewDay().GetName(vaulttest.GetEpoch()); first.Day != want {
		t.Errorf("the vaults are of the day %q, want %q", first.Day, want)
	}
	if first.Counted != nil {
		t.Errorf("a count is beside the vaults: %+v", first.Counted)
	}
	if len(first.Vaults) != len(target) {
		t.Fatalf("overview returned %d of %d vaults", len(first.Vaults), len(target))
	}
	for item, one := range first.Vaults {
		if one.ID != string(target[item].ID) || one.Name == "" || one.Path == "" {
			t.Errorf("the vault stands as %+v", one)
		}
		if one.ReviewCards != 0 || one.Due != 0 || one.New != 0 ||
			len(one.Decks) != 0 || len(one.Presets) != 0 || one.Unread != "" {
			t.Errorf("%s arrived counted: %+v", one.Name, one)
		}
	}
}

// Each vault's count is a message of its own, so a vault of fifty thousand
// cards holds up nothing but itself.
func TestEachVaultsCountArrivesOnItsOwn(t *testing.T) {
	handler, target := newAPI(t, getDeck(), getOtherVault())

	// The vaults are read when the window opens them, and what a count evaluates to
	// is what is under test here.
	front(t, handler)

	stream, err := newFlashcardsClient(t, handler).WatchCardsDue(
		t.Context(), &api.WatchCardsDueRequest{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stream.Close)
	if !stream.Receive() {
		t.Fatalf("overview stream empty: %v", stream.Err())
	}

	counts := make(map[string]int, len(target))
	for stream.Receive() {
		response := stream.Msg()
		if len(response.Vaults) != 0 {
			t.Errorf("the vaults were listed again: %+v", response.Vaults)
		}
		one := response.Counted
		if one.ReviewCards != 1 || one.New != 1 {
			t.Errorf("%s comes to %+v", one.Name, one)
		}
		counts[one.ID]++
	}
	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
	for _, v := range target {
		if counts[string(v.ID)] != 1 {
			t.Errorf("the vault %s was counted %d times", string(v.ID), counts[string(v.ID)])
		}
	}
}

// The time the user waits when the review window opens on an installation with several vaults.
// The first two benchmarks measure the time to display the vault list and the time until the
// last vault count arrives; the third measures counting every vault in one response.
func BenchmarkWatchCardsDue(b *testing.B) {
	const vaults, cards, days, perDay = 4, 5000, 60, 100

	target := make([]vaulttest.Notes, 0, vaults)
	for range vaults {
		target = append(target, benchDeck(cards))
	}
	handler, all := newAPI(b, target...)
	for _, v := range all {
		benchAnswers(b, handler, v, cards, days, perDay)
	}

	ctx := b.Context()
	client := reviewClient{reviewHandler: handler}

	// The schedule caches are filled before the clock starts, which is what a
	// person's second opening of a day costs.
	for _, v := range all {
		if _, err := handler.getFlashReview().Counts.CardsDue.Execute(ctx, v); err != nil {
			b.Fatal(err)
		}
	}

	// A vault is read when the window opens it, and that is done before the
	// clock starts: what is measured here is what counting one costs.
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for _, v := range all {
		for handler.countVault(ctx, v).Counted.IsIndexing {
			select {
			case <-ctx.Done():
				b.Fatal(ctx.Err())
			case <-ticker.C:
			}
		}
	}

	b.Run("TheListOnScreen", func(b *testing.B) {
		for b.Loop() {
			stream, err := client.WatchCardsDue(ctx, &api.WatchCardsDueRequest{})
			if err != nil {
				b.Fatal(err)
			}
			if !stream.Receive() {
				b.Fatal(stream.Err())
			}
			stream.Close()
		}
	})

	b.Run("EveryCountIn", func(b *testing.B) {
		for b.Loop() {
			stream, err := client.WatchCardsDue(ctx, &api.WatchCardsDueRequest{})
			if err != nil {
				b.Fatal(err)
			}
			// The body is empty because the whole stream is the measurement.
			for stream.Receive() {
			}
			if err := stream.Err(); err != nil {
				b.Fatal(err)
			}
			stream.Close()
		}
	})

	b.Run("OneAfterAnother", func(b *testing.B) {
		for b.Loop() {
			for _, v := range all {
				if one := handler.countVault(ctx, v).Counted; one.Unread != "" {
					b.Fatal(one.Unread)
				}
			}
		}
	})
}

func benchDeck(cards int) vaulttest.Notes {
	const decks = 20
	out := vaulttest.Notes{"Term.md": getDeck()["Term.md"]}
	constructed := make([]*strings.Builder, decks)
	for item := range constructed {
		constructed[item] = &strings.Builder{}
		constructed[item].WriteString("---\ntype: deck\n---\n")
	}
	for entry := range cards {
		fmt.Fprintf(constructed[entry%decks],
			"\n## Card %d ^%s\n\n[[Term]]\n\n### Word\n\nword %d\n\n### Meaning\n\nmeaning %d\n",
			entry, benchMark(entry), entry, entry)
	}
	for elem, one := range constructed {
		out[fmt.Sprintf("decks/Deck%02d.md", elem)] = vaulttest.NewDeck(one.String())
	}
	return out
}

func benchMark(n int) string {
	const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
	out := make([]byte, 10)
	for item := range out {
		out[item] = alphabet[n%len(alphabet)]
		n /= len(alphabet)
	}
	return string(out)
}

func benchAnswers(b *testing.B, handler *API, v domain.Vault, cards, days, perDay int) {
	b.Helper()
	ctx := b.Context()

	pos := vaulttest.GetEpoch().Add(-time.Duration(days) * 24 * time.Hour)
	card := 0
	for day := range days {
		when := pos.Add(time.Duration(day) * 24 * time.Hour)
		run, err := handler.getFlashReview().Reviews.Log.Open(ctx, v, when)
		if err != nil {
			b.Fatal(err)
		}
		for one := range perDay {
			if err := run.Append(ctx, review.Answer{
				ID:         fmt.Sprintf("%s%06d%010d", v.ID, day, one),
				ReviewCard: review.CardID{Card: benchMark(card % cards), Template: "Say it"},
				At:         when.Add(time.Duration(one) * time.Minute),
				Rating:     review.Rating(one%4 + 1),
				Took:       4 * time.Second,
			}); err != nil {
				b.Fatal(err)
			}
			card++
		}
	}
}

func getReviewDay() review.Day {
	return review.Day{Starts: review.DayStartTime, In: time.Local}
}
