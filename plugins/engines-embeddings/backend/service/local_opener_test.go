//go:build !android

package service

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/engine"
)

// A model that names no width is refused before the runtime is loaded, and the opener answers no embedder.
func TestTheLocalOpenerRefusesAModelWithNoWidth(t *testing.T) {
	open := newLocalModelOpener(onnx.NewLibrary(), engine.Fetch{}, nil, nil)

	emb, err := open(t.Context(), model.ModelInfo{Name: "Xenova/bge-m3", MaxTokens: 512}, model.LocalModel{Name: "Xenova/bge-m3", Provider: "cpu"})

	if err == nil || !strings.Contains(err.Error(), "dimensions must be positive") {
		t.Errorf("open a model with no width: %v, want the dimensions refused", err)
	}
	if emb != nil {
		t.Errorf("open a model with no width answered the embedder %v, want none", emb)
	}
}
