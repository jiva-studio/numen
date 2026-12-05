package service

import (
	"errors"
	"testing"

	modelprocess "github.com/jiva-studio/numen/libs/plugin/sdk-go/process"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/engine"
)

func TestOpenerNonMockPropagatesOpenError(t *testing.T) {
	srv := server.New()
	sessions := modelprocess.NewModelSessions(srv, func(string, error) {})
	cfg := settings.NewDefaultConfig()
	cfg.Runtime = "/nonexistent/libonnxruntime.so"
	cfg.ShouldDownload = false

	_, err := newOpener(engine.NewLibrary(), nil, sessions)(t.Context(), cfg)
	if err == nil {
		t.Fatal("expected error when runtime does not exist")
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("server Close = %v", err)
	}
}

type closeErrRecognizer struct {
	engine.MockRecognizer
	err error
}

func (c closeErrRecognizer) Close() error { return c.err }

func TestActiveRecognizerCloseReleasesSession(t *testing.T) {
	released := false
	wantErr := errors.New("close failed")
	ar := activeRecognizer{
		Recognizer: closeErrRecognizer{err: wantErr},
		release:    func() { released = true },
	}
	if err := ar.Close(); !errors.Is(err, wantErr) {
		t.Fatalf("Close = %v, want %v", err, wantErr)
	}
	if !released {
		t.Fatal("Close did not call release")
	}
}
