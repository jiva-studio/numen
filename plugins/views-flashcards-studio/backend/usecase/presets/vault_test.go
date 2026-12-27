package presets_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	machineclock "github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

func getVault() vaulttest.Notes {
	return vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n"+
			"\n## Say it\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n"),
		"decks/Words.md": vaulttest.NewDeck("---\ntype: deck\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n" +
			"\n### Meaning\n\nCompost made of fallen leaves alone\n"),
		"decks/Roots.md": vaulttest.NewDeck("---\ntype: deck\n---\n" +
			"\n## Taproot ^k7m2xq9fzp\n\n[[Term]]\n\n### Word\n\nTaproot\n" +
			"\n### Meaning\n\nThe main root, growing straight down\n"),
	}
}

// presetUseCases is the use cases of the presets, made over one set of collaborators.
type presetUseCases struct {
	Read       presets.Read
	GetForDeck presets.GetForDeck
	List       presets.List
	Point      presets.Point
	Save       presets.Save
}

func createPresetUseCases(cfg presets.Config) presetUseCases {
	return presetUseCases{
		Read: presets.NewRead(cfg), GetForDeck: presets.NewGetForDeck(cfg), List: presets.NewList(cfg),
		Point: presets.NewPoint(cfg), Save: presets.NewSave(cfg),
	}
}

// vaulted is one vault on disk, and the presets built over it.
type vaulted struct {
	vault   domain.Vault
	env     vaulttest.Env
	presets presetUseCases
	notes   vaulttest.Queries
	links   ports.LinkQueries
	scan    func(ctx context.Context, v domain.Vault, paths []string) error
	indexed *[]string
}

func openVault(tb testing.TB, notes vaulttest.Notes) vaulted {
	tb.Helper()
	env := vaulttest.New(tb, notes)
	indexed := new([]string)
	scanned := func(_ context.Context, _ domain.Vault, paths []string) error {
		*indexed = append(*indexed, paths...)
		return nil
	}

	deckPresets := createPresetUseCases(presets.Config{
		Readers:  env.Ports.Readers,
		Writers:  env.Ports.Writers,
		Links:    env.Queries,
		Notes:    env.Queries,
		Problems: env.Queries,
		Index:    scanned,
		Now:      vaulttest.NewClock(),
		LinkWriter: cards.NewWrite(
			env.Ports.Readers, env.Ports.Writers, env.Queries, scanned, vaulttest.NewClock(), machineclock.Entropy{}),
	})

	return vaulted{
		vault:   env.Vault,
		env:     env,
		presets: deckPresets,
		notes:   env.Queries,
		links:   env.Queries,
		scan:    scanned,
		indexed: indexed,
	}
}

func read(t *testing.T, v domain.Vault, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(v.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func busy(context.Context, domain.Vault, []string) error {
	return errors.New("the index is busy")
}

func getToday() review.Day {
	return review.Day{Starts: review.DayStartTime, In: time.Local}
}
