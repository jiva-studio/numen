package service

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/model"
)

type commandModel struct {
	*listeningRecognizer
	isClosed atomic.Bool
}

func (m *commandModel) Close() error {
	m.isClosed.Store(true)
	return nil
}

func TestCacheTranscriptsBySelectedModel(t *testing.T) {
	w := newWire(t)
	close(w.recognizer.release)
	listed, err := listModels(t.Context(), lecture)
	if err != nil || len(listed) < 2 {
		t.Fatalf("listed models = %v, %v", listed, err)
	}
	selected := listed[1]
	selectedModel := &commandModel{listeningRecognizer: &listeningRecognizer{
		startCh: make(chan struct{}), release: make(chan struct{}),
	}}
	close(selectedModel.release)
	var opens atomic.Int32
	commands, err := newCommands(w.transcriber, func(_ context.Context, cfg settings.ParakeetModel) (model.Model, error) {
		if cfg.Name != selected.ID {
			t.Errorf("opened %q, want %q", cfg.Name, selected.ID)
		}
		opens.Add(1)
		return selectedModel, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"", selected.ID, selected.ID} {
		if _, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: lecture, ItemID: id}); err != nil {
			t.Fatal(err)
		}
		w.waitUntilNoTask(t)
	}

	if got := opens.Load(); got != 1 || selectedModel.opened.Load() != 1 || !selectedModel.isClosed.Load() {
		t.Errorf("selected model opened %d times, heard %d recordings, closed = %v", got, selectedModel.opened.Load(), selectedModel.isClosed.Load())
	}
	if got := w.recognizer.opened.Load(); got != 1 {
		t.Errorf("default model heard %d recordings, want 1", got)
	}

	listing, err := w.texts.ListVersions(t.Context(), lecture)
	if err != nil {
		t.Fatal(err)
	}
	fileHash := domain.HashContent([]byte(lectureSound))
	keys := map[string]bool{}
	for _, version := range listing.Versions {
		keys[version.Key] = true
		if version.InputHash != fileHash {
			t.Errorf("version %q has input hash %q, want %q", version.Key, version.InputHash, fileHash)
		}
	}
	if len(keys) != 2 || !keys[fileHash] || !keys[fileHash+"-"+selected.ID] {
		t.Errorf("transcript keys = %v, want one default and one for %s", keys, selected.ID)
	}
}
