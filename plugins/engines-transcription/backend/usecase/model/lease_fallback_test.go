package model

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
)

type failingOpenModel struct {
	usedModel
	openErr error
}

func (m *failingOpenModel) Open(context.Context, []byte) (ports.Recording, error) {
	return nil, m.openErr
}

func TestLeaseErrorAndFallbackPaths(t *testing.T) {
	// Open failure releases the lease use count so retirement closes the model.
	errOpen := errors.New("bad audio")
	fm := &failingOpenModel{openErr: errOpen}
	holder := NewHolder(settings.NewDefaultConfig(), func(context.Context, settings.Config) (Model, error) {
		return fm, nil
	}, &closeErrors{})

	rec, err := holder.GetRecognizer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rec.Open(t.Context(), []byte("x")); !errors.Is(err, errOpen) {
		t.Fatalf("Open() err = %v, want %v", err, errOpen)
	}
	if err := holder.Close(); err != nil {
		t.Fatal(err)
	}
	if fm.closes != 1 {
		t.Errorf("closes = %d, want 1", fm.closes)
	}

	// Retired+closed lease falls back to current recognizer for Open and Transcribe,
	// propagating GetRecognizer errors and succeeding when opener succeeds.
	errReopen := errors.New("reopen failed")
	calls := 0
	var reopened *usedModel
	holder2 := NewHolder(settings.NewDefaultConfig(), func(_ context.Context, cfg settings.Config) (Model, error) {
		calls++
		switch calls {
		case 1:
			return &usedModel{name: "first"}, nil
		case 2:
			return nil, errReopen
		case 3:
			return nil, errReopen
		default:
			reopened = &usedModel{name: cfg.Model.Name}
			return reopened, nil
		}
	}, &closeErrors{})

	oldRec, err := holder2.GetRecognizer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// Close retires and closes oldRec since uses == 0.
	if err := holder2.Close(); err != nil {
		t.Fatal(err)
	}
	// Open on closed lease -> openOnCurrent -> GetRecognizer fails.
	if _, err := oldRec.Open(t.Context(), nil); !errors.Is(err, errReopen) {
		t.Errorf("Open on closed lease err = %v, want %v", err, errReopen)
	}
	// Transcribe on closed lease -> GetRecognizer fails.
	if _, err := oldRec.Transcribe(t.Context(), speech.Audio{}); !errors.Is(err, errReopen) {
		t.Errorf("Transcribe on closed lease err = %v, want %v", err, errReopen)
	}
	// Transcribe on closed lease -> GetRecognizer succeeds and delegates to new model.
	got, err := oldRec.Transcribe(t.Context(), speech.Audio{})
	if err != nil || got != settings.GetModels()[0].Name {
		t.Errorf("Transcribe fallback = %q, %v; want %q, nil", got, err, settings.GetModels()[0].Name)
	}
	if err := holder2.Close(); err != nil {
		t.Fatal(err)
	}
}
