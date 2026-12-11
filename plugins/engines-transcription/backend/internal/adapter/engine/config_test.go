package engine

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/onnx"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
)

func TestOpenWithoutLibraryReturnsErrNoLibrary(t *testing.T) {
	t.Setenv(onnx.EnvLibrary, "")
	if _, err := Open(t.Context(), NewRuntime(), settings.Config{}, nil); !errors.Is(err, onnx.ErrNoLibrary) {
		t.Errorf("Open without library = %v, want %v", err, onnx.ErrNoLibrary)
	}
}
