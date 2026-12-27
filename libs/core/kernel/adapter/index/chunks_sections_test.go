package index

import (
	"testing"

	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestASectionSurvivesTheWayASourceIsHandedOver(t *testing.T) {
	t.Parallel()
	// A source is written through the port, which is a second shape of a chunk
	// and a place a field is dropped in silence. Everything below here can be
	// right and a section still be unfindable.
	ctx := t.Context()
	db := openDB(t)

	if err := db.Chunks().Sources().SaveExtraction(ctx, getFirstVault().ID, domain.SourceChunks{
		Source: domain.Source{
			FileStat: domain.FileStat{
				Path: "library/chaitanya.pdf", Kind: domain.KindFile, Size: 1000, ModTime: getWalkedTime(),
			},
			ContentHash: "hash",
			Recipe:      "pdf",
		},
		Chunks: []domain.Chunk{{
			Start: 0, Length: 60, Location: "Madhavendra Puri",
			Opens: []string{"Madhavendra Puri"},
			Text:  "Madhavendra Puri appeared in the fourteenth century.",
			Small: []domain.Chunk{{Start: 0, Length: 60, Text: "Madhavendra Puri appeared."}},
		}},
	}); err != nil {
		t.Fatal(err)
	}

	named, err := db.Chunks().Search().GetNamedSections(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "Madhavendra Puri", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(named) != 1 {
		t.Fatalf("%d sections came back, want the one the source names", len(named))
	}
	if named[0].Start != 0 {
		t.Errorf("the section came back at %d, and it begins at 0", named[0].Start)
	}
}
