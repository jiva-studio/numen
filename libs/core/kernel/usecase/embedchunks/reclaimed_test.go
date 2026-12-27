package embedchunks_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
)

// A vector is computed once and reclaimed by every vault that holds the same
// text. What the coarse pass reads is the same either way, so whether a passage
// enters the rerank is determined by its text.
func TestAReclaimedVectorCarriesTheCoarseFormItWasBoughtWith(t *testing.T) {
	t.Parallel()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetDistinctWords(libraryfake.GetSanskrit(), 900)), 1)

	model := &faint{dims: dimensions}
	index.fit(t, model, false)
	embed := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf, libraryfake.GetSecond().ID: shelf}, index, sourcefake.Wrap(model))
	embed.BatchCharacters = 4000

	cutBooks(t, index, shelf, libraryfake.GetFirst())
	if _, err := embed.EmbedWithProgress(t.Context(), libraryfake.GetFirst(), nil, nil); err != nil {
		t.Fatal(err)
	}

	bought := map[string]vector.StoredVector{}
	for _, group := range index.written.groups {
		for _, v := range group {
			bought[hex.EncodeToString(v.Hash)] = v
		}
	}
	if len(bought) == 0 {
		t.Fatal("nothing was bought")
	}

	index.written.groups = nil
	small := cutBooks(t, index, shelf, libraryfake.GetSecond())
	res, err := embed.EmbedWithProgress(t.Context(), libraryfake.GetSecond(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused != len(small) {
		t.Fatalf("the second vault reclaimed %d vectors, want one for each of its %d chunks", res.Reused, len(small))
	}
	index.checkEmbeddedOnce(t, libraryfake.GetSecond(), model, small)

	for _, group := range index.written.groups {
		for _, v := range group {
			was := bought[hex.EncodeToString(v.Hash)]
			if !bytes.Equal(v.Coarse, was.Coarse) {
				t.Fatalf("a reclaimed vector carries %d coarse bytes that differ from the %d it was bought with",
					countDifferingBytes(v.Coarse, was.Coarse), len(was.Coarse))
			}
		}
	}
}

// faint answers with a direction that leans on one dimension, so the rest sit
// below half a quantized step and are stored as zero. Which way a stored zero
// leans is what the two coarse forms have to agree about.
type faint struct{ dims int }

func (f *faint) Describe() searchsource.Description {
	return searchsource.Description{Name: "faint", Width: f.dims}
}

func (*faint) Close() error { return nil }

func (f *faint) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for i := range texts {
		v := make([]float32, f.dims)
		v[i%f.dims] = 1
		for j := range v {
			if v[j] == 0 {
				v[j] = 1e-6
			}
		}
		out = append(out, v)
	}
	return out, nil
}

func countDifferingBytes(a, b []byte) int {
	var n int
	for i := range a {
		if i < len(b) && a[i] != b[i] {
			n++
		}
	}
	return n
}
