package service

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/adapter/hostports"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/neighborhood"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/note"
)

func getJoinedVault() vaulttest.Notes {
	return vaulttest.Notes{
		"Term.md": getDeck()["Term.md"],
		"Mold.md": vaulttest.NewPage("Mold", "---\ntype: note\n---\n"+
			"\n# Leaf mold\n\nLeaves left in a heap for two winters, and nothing else.\n"),
		"decks/Words.md": vaulttest.NewDeck("---\ntype: deck\n---\n"+
			"\nFrom [[Mold]].\n"+
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n"+
			"\n### Meaning\n\nCompost made of fallen leaves alone\n",
			vaulttest.NewLink("Mold", "Mold.md"), vaulttest.NewLink("Term", "Term.md")),
	}
}

// A note the deck points at that cannot be read is reported with the same error
// the editor reports, so a rejected note has one vocabulary across the windows.
func TestGetDeckNeighborhood_UnreadableNoteMatchesEditorError(t *testing.T) {
	handler, target := newAPI(t, getJoinedVault())
	v := target[0]

	// The index still resolves the link; the file behind it is gone. This is the
	// ordinary case of a note deleted since the last scan.
	if err := os.Remove(filepath.Join(v.Path, "Mold.md")); err != nil {
		t.Fatal(err)
	}

	out, err := handler.GetDeckNeighborhood(t.Context(), &api.GetDeckNeighborhoodRequest{
		Vault: string(v.ID), Deck: "decks/Words.md",
	})
	if err != nil {
		t.Fatal(err)
	}

	var found *api.DeckNeighbor
	for _, one := range out.Notes {
		if one.Path == "Mold.md" {
			found = one
		}
	}
	if found == nil {
		t.Fatalf("the note the deck points at is not among %+v", out.Notes)
	}
	if found.Error == api.ErrorCodeUnspecified {
		t.Fatal("a note that is not there came back without an error")
	}
	if got := found.Error; got != api.ErrorCodeNotFound {
		t.Errorf("a note that is not there fails as %v", got)
	}
	if found.Body != "" {
		t.Errorf("a note that could not be read came with prose: %q", found.Body)
	}
}

// brokenLinks is an index that cannot say what a note points at.
type brokenLinks struct{ ports.LinkQueries }

func (brokenLinks) ListLinks(context.Context, domain.VaultID, string) ([]domain.ResolvedLink, error) {
	return nil, errors.New("the index is out of reach")
}

// The index being out of reach is an internal failure and not an empty
// neighborhood.
func TestAnIndexOutOfReachIsAnInternalFailureForReadingAround(t *testing.T) {
	handler, target := newAPI(t, getJoinedVault())
	handler.neighborhood = neighborhood.NewShow(
		note.NewShowLinks(brokenLinks{}), nil, note.NewRead(hostports.Readers{GetVault: handler.getHostVault}))

	_, err := handler.GetDeckNeighborhood(t.Context(), &api.GetDeckNeighborhoodRequest{
		Vault: string(target[0].ID), Deck: "decks/Words.md",
	})
	if code := codeOf(err); code != server.CodeInternal {
		t.Errorf("reading around answered %v", err)
	}
}
