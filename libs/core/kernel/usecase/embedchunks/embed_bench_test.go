package embedchunks_test

import (
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
)

func BenchmarkEmbedDuplicates(b *testing.B) {
	cases := []struct {
		name      string
		chunks    int
		dupsRatio float64
	}{
		{name: "chunks=100/dups=0pct", chunks: 100, dupsRatio: 0.0},
		{name: "chunks=100/dups=50pct", chunks: 100, dupsRatio: 0.5},
		{name: "chunks=100/dups=90pct", chunks: 100, dupsRatio: 0.9},
		{name: "chunks=100/dups=100pct", chunks: 100, dupsRatio: 1.0},
		{name: "chunks=500/dups=0pct", chunks: 500, dupsRatio: 0.0},
		{name: "chunks=500/dups=50pct", chunks: 500, dupsRatio: 0.5},
		{name: "chunks=500/dups=90pct", chunks: 500, dupsRatio: 0.9},
		{name: "chunks=500/dups=100pct", chunks: 500, dupsRatio: 1.0},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			uniqueCount := max(1, int(float64(tc.chunks)*(1.0-tc.dupsRatio)))
			uniqueParts := make([]string, uniqueCount)
			for i := range uniqueCount {
				uniqueParts[i] = fmt.Sprintf("Unique section %d %s", i, libraryfake.GetWords(libraryfake.GetSanskrit(), 150))
			}

			parts := make([]string, tc.chunks)
			for i := range tc.chunks {
				parts[i] = uniqueParts[i%uniqueCount]
			}

			shelf := libraryfake.NewLibrary()
			shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(b, "A Book", parts...), 1)

			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				b.StopTimer()
				index := openChunkIndex(b)
				cutBooks(b, index, shelf, libraryfake.GetFirst())
				model := &embedder{dims: dimensions}
				embed := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(model))
				embed.BatchCharacters = 4000
				b.StartTimer()

				if _, err := embed.EmbedWithProgress(b.Context(), libraryfake.GetFirst(), nil, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
