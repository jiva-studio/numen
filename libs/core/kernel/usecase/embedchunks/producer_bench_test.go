package embedchunks

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// flatModel gives every text the same vector.
type flatModel struct{ searchsource.Description }

func (m flatModel) Describe() searchsource.Description { return m.Description }

func (m flatModel) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = make([]float32, m.Width)
		out[i][0] = 1
	}
	return out, nil
}

func BenchmarkEmbedBatchDuplicates(b *testing.B) {
	cases := []struct {
		name      string
		chunks    int
		dupsRatio float64
	}{
		{name: "batch=100/dups=0pct", chunks: 100, dupsRatio: 0.0},
		{name: "batch=100/dups=50pct", chunks: 100, dupsRatio: 0.5},
		{name: "batch=100/dups=90pct", chunks: 100, dupsRatio: 0.9},
		{name: "batch=100/dups=100pct", chunks: 100, dupsRatio: 1.0},
		{name: "batch=500/dups=0pct", chunks: 500, dupsRatio: 0.0},
		{name: "batch=500/dups=50pct", chunks: 500, dupsRatio: 0.5},
		{name: "batch=500/dups=90pct", chunks: 500, dupsRatio: 0.9},
		{name: "batch=500/dups=100pct", chunks: 500, dupsRatio: 1.0},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			uniqueCount := max(1, int(float64(tc.chunks)*(1.0-tc.dupsRatio)))
			uniqueTexts := make([]string, uniqueCount)
			for i := range uniqueCount {
				uniqueTexts[i] = fmt.Sprintf("Unique chunk %d %s", i, strings.Repeat("udyana ", 50))
			}

			texts := make([]string, tc.chunks)
			results := make([]domain.SearchResult, tc.chunks)
			for i := range tc.chunks {
				txt := uniqueTexts[i%uniqueCount]
				texts[i] = txt
				results[i] = domain.SearchResult{
					ChunkID:   domain.ChunkID(fmt.Sprintf("chunk-%d", i)),
					Path:      "book.epub",
					ChunkHash: domain.HashContent([]byte(txt)),
				}
			}

			model := flatModel{searchsource.Description{Name: "fake", Width: 32}}
			produce := newProducer(Embed{vectors: noKeptVectors{}}, nil)
			infer := inferrer{source: sourcefake.Wrap(model)}

			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				prep, err := produce.prepareBatch(b.Context(), model.Description, searchsource.Place{}, results, texts)
				if err != nil {
					b.Fatal(err)
				}
				if _, err := infer.inferBatch(b.Context(), prep); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
