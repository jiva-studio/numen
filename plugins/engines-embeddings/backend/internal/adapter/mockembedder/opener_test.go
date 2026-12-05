package mockembedder

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

func TestTheCatalogHoldsTheMockModelWhateverTheSettingsName(t *testing.T) {
	var c Catalog
	c.Reload()

	if c.Choose("unknown-model") {
		t.Error("a choice changed the model to open")
	}
	info, _ := c.GetModel()
	if info.Name != GetModel().Name || c.GetError() != nil {
		t.Errorf("model %q with error %v, want %q and none", info.Name, c.GetError(), GetModel().Name)
	}
}

func TestAnOpeningWaitsForItsHoldAndEndsWithItsContext(t *testing.T) {
	opener := Opener{LogPath: "log", HoldFile: "hold", OpenHold: time.Minute}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := opener.Open(canceled, model.ModelInfo{}, model.LocalModel{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("a canceled opening = %v, want context.Canceled", err)
	}

	synctest.Test(t, func(t *testing.T) {
		before := time.Now()
		opened, err := opener.Open(t.Context(), model.ModelInfo{}, model.LocalModel{})
		if err != nil || time.Since(before) != time.Minute {
			t.Fatalf("opened after %v with %v, want after a minute", time.Since(before), err)
		}
		if embedder, ok := opened.(Embedder); !ok || embedder.LogPath != "log" || embedder.HoldFile != "hold" {
			t.Errorf("opened %+v", opened)
		}
	})
}
