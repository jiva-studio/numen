package mockembedder

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

func TestTheCatalogKeepsTheMockModelForAnyChosenName(t *testing.T) {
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
		type opening struct {
			embedder ports.Embedder
			err      error
		}
		done := make(chan opening, 1)
		go func() {
			embedder, err := opener.Open(t.Context(), model.ModelInfo{}, model.LocalModel{})
			done <- opening{embedder, err}
		}()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("opened before the hold ended")
		default:
		}
		time.Sleep(time.Minute)
		got := <-done
		opened, err := got.embedder, got.err
		if err != nil {
			t.Fatalf("opened with %v", err)
		}
		if embedder, ok := opened.(Embedder); !ok || embedder.LogPath != "log" || embedder.HoldFile != "hold" {
			t.Errorf("opened %+v", opened)
		}
	})
}
