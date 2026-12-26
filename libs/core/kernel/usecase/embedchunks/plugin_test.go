package embedchunks

import (
	"context"
	"errors"
	"testing"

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
