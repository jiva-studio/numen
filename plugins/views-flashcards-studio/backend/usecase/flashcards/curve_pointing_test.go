package flashcards_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

func atOnceGoals() []struct {
	name   string
	preset review.Preset
} {
	return []struct {
		name   string
		preset review.Preset
	}{
		{"minutes", review.Preset{
			Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
			Retention: 0.87, Rule: review.RuleInterval, Interval: 21,
			Counts: review.BudgetUnitCards, Backlog: 100, IsEvenLoad: true,
		}},
		{"retention", review.Preset{
			Goal: review.GoalRetention, MinutesADay: 20, NewADay: 6, ReviewsADay: 30,
			Retention: 0.9, Rule: review.RuleInterval, Interval: 21,
			Counts: review.BudgetUnitCards, Backlog: 60, IsEvenLoad: true,
		}},
		{"a date", review.Preset{
			Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 45),
			MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
			Retention: 0.9, Rule: review.RuleInterval, Interval: 7,
			Counts: review.BudgetUnitCards, IsEvenLoad: true,
		}},
	}
}

func describeCurve(c flashcards.Curve) string {
	return fmt.Sprintf("%v", c)
}

func curveLoad(cards int) vaulttest.Notes {
	const settings = "goal: minutes_a_day\nminutes_a_day: 20\nnew_a_day: 8\n" +
		"reviews_a_day: 45\nretention: 0.87\n"
	out := loadDeck(cards)
	out["Small.md"] = vaulttest.NewPreset("Small", "---\ntype: preset\n"+settings+"---\n")
	out["Large.md"] = vaulttest.NewPreset("Large", "---\ntype: preset\n"+settings+"---\n")
	for item := range 20 {
		to := "Large"
		if item == 0 {
			to = "Small"
		}
		path := fmt.Sprintf("decks/Deck%02d.md", item)
		out[path] = addPresetLink(out[path], to)
	}
	return out
}

func curveWhole(cards int) vaulttest.Notes {
	out := loadDeck(cards)
	out["Whole.md"] = vaulttest.NewPreset("Whole", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 20\n"+
		"new_a_day: 8\nreviews_a_day: 45\nretention: 0.87\n---\n")
	for item := range 20 {
		path := fmt.Sprintf("decks/Deck%02d.md", item)
		out[path] = addPresetLink(out[path], "Whole")
	}
	return out
}

// The curve of a preset holding the whole vault, at four sizes of it.
// The projection cost depends on the review cards the preset holds. The log grows with the vault
// at half an answer per review card, as in the row above. The schedule cache is filled before
// the clock starts, which is what opening a preset tab costs.
func BenchmarkCurveCards(b *testing.B) {
	for _, cards := range []int{500, 5000, 20000, 50000} {
		b.Run(fmt.Sprint(cards), func(b *testing.B) {
			s := openVault(b, curveWhole(cards))
			loadAnswers(b, s, vaulttest.GetEpoch(), cards, 180, max(1, cards*150/50000))

			ctx := b.Context()
			if _, err := s.schedules.Execute(ctx, s.vault); err != nil {
				b.Fatal(err)
			}
			p := review.Preset{
				Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
			}
			curves := s.curves(vaulttest.GetEpoch())
			if _, err := curves.Execute(ctx, s.vault, "Whole.md", p); err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				if _, err := curves.Execute(ctx, s.vault, "Whole.md", p); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// The curve of one preset, over fifty thousand review cards in twenty decks answered a hundred
// and fifty times a day for six months.
// One preset holds a deck of the vault and the other holds the rest, so the two rows compared
// show what a curve pays for the decks it does not schedule. The schedule cache is filled before
// the clock starts.
func BenchmarkPresetCurve(b *testing.B) {
	const cards = 50000
	s := openVault(b, curveLoad(cards))
	loadAnswers(b, s, vaulttest.GetEpoch(), cards, 180, 150)

	ctx := b.Context()
	if _, err := s.schedules.Execute(ctx, s.vault); err != nil {
		b.Fatal(err)
	}
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}
	curves := s.curves(vaulttest.GetEpoch())

	for _, path := range []string{"Small.md", "Large.md"} {
		if _, err := curves.Execute(ctx, s.vault, path, p); err != nil {
			b.Fatal(err)
		}
		b.Run(strings.TrimSuffix(path, ".md"), func(b *testing.B) {
			for b.Loop() {
				if _, err := curves.Execute(ctx, s.vault, path, p); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// closing wraps the vault's file readers and cancels the request at the first
// read, simulating a closed window while its decks are being read.
type closing struct {
	inner  ports.VaultReaders
	cancel context.CancelFunc
}

func (r closing) Open(v domain.Vault) (ports.VaultReader, error) {
	one, err := r.inner.Open(v)
	if err != nil {
		return nil, err
	}
	return closingReader{VaultReader: one, cancel: r.cancel}, nil
}

type closingReader struct {
	ports.VaultReader
	cancel context.CancelFunc
}

func (r closingReader) Read(ctx context.Context, path string) ([]byte, error) {
	r.cancel()
	return r.VaultReader.Read(ctx, path)
}

// A deck that could not be read contributes no review card, and a request that
// was canceled read none of them. A curve over no cards is not the answer to
// what the preset holds.
func TestProjectCurve_ErrorsOnCanceledContext(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	customCards := flashcards.NewListReviewCards(closing{inner: s.env.Ports.Readers, cancel: cancel}, s.notes, cards.NewRead(closing{inner: s.env.Ports.Readers, cancel: cancel}, s.links))
	curves := flashcards.NewProjectCurve(customCards, s.schedules, s.presets, getToday(), newFakeClock(getNoon()))

	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}
	got, err := curves.Execute(ctx, s.vault, "Sanskrit.md", p)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("a curve drawn after the request was canceled gave %+v, %v", got, err)
	}
}

// sanskrit is the identifier of the preset of that name, so a deck can reference
// it by identifier.
const sanskrit = "01M02ACGM0FYMSXNDP29C90JNR"

func newPointedNotes() vaulttest.Notes {
	return vaulttest.Notes{
		"Term.md": getVault()["Term.md"],
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\ntype: preset\nid: "+sanskrit+"\ngoal: minutes_a_day\n"+
			"minutes_a_day: 20\nnew_a_day: 8\nreviews_a_day: 45\nretention: 0.87\n---\n\n# Sanskrit\n"),
		"Grammar.md": vaulttest.NewPreset("Grammar", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 15\n"+
			"new_a_day: 5\nreviews_a_day: 30\nretention: 0.9\n---\n\n# Grammar\n"),
		"Quiet.md": vaulttest.NewPreset("Quiet", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 10\n"+
			"new_a_day: 4\nreviews_a_day: 20\nretention: 0.85\n---\n\n# Quiet\n"),
		"decks/Roots.md":  newPointingDeck("Sanskrit", "Sanskrit.md", 0, 8),
		"decks/Verbs.md":  newPointingDeck("Sanskrit", "Sanskrit.md", 8, 8),
		"decks/Chants.md": newPointingDeck("note://"+sanskrit, "Sanskrit.md", 16, 8),
		"decks/Cases.md":  newPointingDeck("Grammar", "Grammar.md", 24, 8),
		"decks/Other.md":  deckOf("", 8, 32),
	}
}

func createPresetLink(to string) string {
	return "links:\n  - to: " + to + "\n    role: ref\n    type: preset\n"
}

func addPresetLink(deck vaulttest.Note, preset string) vaulttest.Note {
	return vaulttest.NewDeck(strings.Replace(deck.Text, "---\ntype: deck\n",
		"---\ntype: deck\n"+createPresetLink(preset), 1), vaulttest.NewPresetLink(preset, preset+".md"))
}

func newPointingDeck(to, preset string, from, cards int) vaulttest.Note {
	out := "---\ntype: deck\n" + createPresetLink(to) + "---\n"
	for i := from; i < from+cards; i++ {
		out += fmt.Sprintf(
			"\n## Word %d ^%s\n\n[[Term]]\n\n### Word\n\nWord %d\n\n### Meaning\n\nMeaning %d\n",
			i, cardID(i), i, i)
	}
	return vaulttest.NewDeck(out, vaulttest.NewPresetLink(to, preset))
}

func recordHistoryAnswers(t *testing.T, s vaulted) {
	t.Helper()
	for _, days := range []int{150, 120, 90} {
		record := s.run(t, getNoon().AddDate(0, 0, -days))
		for card := 0; card < 40; card += 8 {
			answer(t, record, cardID(card), 4*time.Second)
			answer(t, record, cardID(card+1), 50*time.Second)
		}
	}
}

func countScheduledCards(t *testing.T, s vaulted, path string) (decks []string, reviewCards int) {
	t.Helper()
	target, err := s.standings.GetDeckPaths(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	for _, deck := range target {
		p, err := s.getDeckPreset.Execute(t.Context(), s.vault, deck)
		if err != nil {
			t.Fatal(err)
		}
		if p.Path == path {
			decks = append(decks, deck)
		}
	}
	found, err := s.standings.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range found {
		if slices.Contains(decks, one.Deck) {
			reviewCards++
		}
	}
	return decks, reviewCards
}

// A curve covers the decks pointing at its preset and evaluates to what a vault of those decks
// alone evaluates to: range, values, marks, decks and review
// cards. The queried vault holds decks of other presets and of none; the comparison vault holds
// only the decks the preset schedules. Both hold one history, so a difference comes from the reading.
func TestACurveIsGeneratedFromTheDecksPointingAtThePreset(t *testing.T) {
	t.Parallel()
	shapes := []struct {
		name string
		path string
	}{
		{"a preset several decks point at", "Sanskrit.md"},
		{"a preset one deck points at", "Grammar.md"},
		{"a preset nothing points at", "Quiet.md"},
	}
	goals := []struct {
		name string
		p    review.Preset
	}{
		{"minutes", review.Preset{
			Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		}},
		{"retention", review.Preset{
			Goal: review.GoalRetention, Retention: 0.87,
			MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		}},
		{"a date", review.Preset{
			Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 20).Truncate(24 * time.Hour),
			MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
			Rule: review.RuleInterval, Interval: 21, Retention: 0.9,
		}},
	}

	for _, shape := range shapes {
		t.Run(shape.name, func(t *testing.T) {
			whole := openVault(t, newPointedNotes())
			recordHistoryAnswers(t, whole)
			decks, reviewCards := countScheduledCards(t, whole, shape.path)

			// The same vault with every deck the preset does not schedule taken
			// out of it, where there is nothing to narrow.
			notes := maps.Clone(newPointedNotes())
			for path := range notes {
				if strings.HasPrefix(path, "decks/") && !slices.Contains(decks, path) {
					delete(notes, path)
				}
			}
			alone := openVault(t, notes)
			recordHistoryAnswers(t, alone)

			for _, goal := range goals {
				t.Run(goal.name, func(t *testing.T) {
					got, err := whole.curves(getNoon()).
						Execute(t.Context(), whole.vault, shape.path, goal.p)
					if err != nil {
						t.Fatal(err)
					}
					want, err := alone.curves(getNoon()).
						Execute(t.Context(), alone.vault, shape.path, goal.p)
					if err != nil {
						t.Fatal(err)
					}

					for _, one := range []flashcards.Curve{got, want} {
						if one.Decks != len(decks) || one.Cards != reviewCards {
							t.Errorf("the curve carries %d decks and %d review cards, and %d decks "+
								"point at %s with %d review cards in them",
								one.Decks, one.Cards, len(decks), shape.path, reviewCards)
						}
					}
					if !reflect.DeepEqual(got, want) {
						t.Errorf("over the whole vault:\n%s\nover its decks alone:\n%s",
							curveOf(got), curveOf(want))
					}
				})
			}
		})
	}
}

func curveOf(c flashcards.Curve) string {
	return fmt.Sprintf("%d decks, %d review cards, %d overdue, %d unbegun\ngrid %v\nnow %+v"+
		"\nsuggested %+v\nat %+v", c.Decks, c.Cards, c.Overdue, c.Unbegun, c.Grid,
		c.Now, c.Suggested, c.Points)
}
