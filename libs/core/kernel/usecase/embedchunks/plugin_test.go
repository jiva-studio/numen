package embedchunks

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type pluginReader struct {
	vaultID domain.VaultID
	path    string
}

func (r pluginReader) ReadPluginSource(_ context.Context, v domain.Vault, path, hash string) (source.PluginText, error) {
	if v.ID != r.vaultID || path != r.path || hash != "current" {
		return source.PluginText{}, source.ErrPluginSourceUnavailable
	}
	return source.PluginText{Text: "Wolves follow the trail."}, nil
}

func TestEmbeddingReadsPluginTextAtThePendingHash(t *testing.T) {
	v := domain.Vault{ID: "writing"}
	chunk := domain.SearchResult{Kind: domain.KindPlugin, Path: "/plugin/example/texts/group/item", FileHash: "current"}
	reader := pluginReader{vaultID: v.ID, path: chunk.Path}
	extractor := extractor{vault: v, pluginReader: func() sourceport.PluginReader { return reader }}
	text, ok, err := extractor.readChunkSource(t.Context(), chunk)
	if err != nil || !ok || text != "Wolves follow the trail." {
		t.Fatalf("current source: %q, %v, %v", text, ok, err)
	}
	chunk.FileHash = "old"
	if text, ok, err := extractor.readChunkSource(t.Context(), chunk); err != nil || ok || text != "" {
		t.Fatalf("outdated source: %q, %v, %v", text, ok, err)
	}
}

type failingPluginReader struct{ err error }

func (r failingPluginReader) ReadPluginSource(context.Context, domain.Vault, string, string) (source.PluginText, error) {
	return source.PluginText{}, r.err
}

func TestPluginReaderRetriesOtherSourcesAfterMissingText(t *testing.T) {
	v := domain.Vault{ID: "writing"}
	chunk := domain.SearchResult{Kind: domain.KindPlugin, Path: "/plugin/example/texts/group/item", FileHash: "current"}
	for _, reader := range []func() sourceport.PluginReader{nil, func() sourceport.PluginReader { return nil }} {
		src := extractor{pluginReader: reader}
		if _, err := src.readPlugin(t.Context(), chunk); !errors.Is(err, source.ErrPluginSourceUnavailable) {
			t.Errorf("missing reader = %v, want unavailable", err)
		}
	}
	reader := pluginReader{vaultID: v.ID, path: chunk.Path}
	src := extractor{vault: v, pluginReader: func() sourceport.PluginReader { return reader }}
	missing := chunk
	missing.Path = "/plugin/example/texts/group/other"
	if _, ok, err := src.readChunkSource(t.Context(), missing); err != nil || ok {
		t.Fatalf("missing plugin source = %v, %v", ok, err)
	}
	if text, ok, err := src.readChunkSource(t.Context(), chunk); err != nil || !ok || text != "Wolves follow the trail." {
		t.Errorf("next source = %q, %v, %v", text, ok, err)
	}
}

func TestEmbeddingSkipsPluginTextWhenItsOwnerCannotAnswer(t *testing.T) {
	chunk := domain.SearchResult{Kind: domain.KindPlugin, Path: "/plugin/example/texts/group/item", FileHash: "current"}
	reader := failingPluginReader{err: errors.New("connection refused")}
	extractor := extractor{pluginReader: func() sourceport.PluginReader { return reader }}
	if text, ok, err := extractor.readChunkSource(t.Context(), chunk); err != nil || ok || text != "" {
		t.Fatalf("source of a failing owner: %q, %v, %v", text, ok, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	reader.err = context.Canceled
	extractor.path = ""
	if _, _, err := extractor.readChunkSource(ctx, chunk); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled read: %v", err)
	}
}

type hangingPluginReader struct {
	reads    *int
	deadline *time.Time
}

func (r hangingPluginReader) ReadPluginSource(ctx context.Context, _ domain.Vault, _, _ string) (source.PluginText, error) {
	*r.reads++
	*r.deadline, _ = ctx.Deadline()
	<-ctx.Done()
	return source.PluginText{}, ctx.Err()
}

func TestEmbeddingWaitsForAHangingOwnerOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 31*time.Second)
		defer cancel()
		deadline, _ := ctx.Deadline()
		var readDeadline time.Time
		reads := 0
		extractor := extractor{pluginReader: func() sourceport.PluginReader { return hangingPluginReader{reads: &reads, deadline: &readDeadline} }}
		for _, item := range []string{"one", "two"} {
			chunk := domain.SearchResult{Kind: domain.KindPlugin, Path: "/plugin/example/texts/group/" + item, FileHash: "current"}
			if _, ok, err := extractor.readChunkSource(ctx, chunk); err != nil || ok {
				t.Fatalf("source of a hanging owner: %v, %v", ok, err)
			}
		}
		if !readDeadline.Equal(deadline.Add(-time.Second)) || ctx.Err() != nil {
			t.Errorf("plugin deadline = %v, want %v, caller error = %v", readDeadline, deadline.Add(-time.Second), ctx.Err())
		}
		if reads != 1 {
			t.Errorf("the hanging owner was read %d times", reads)
		}
	})
}
