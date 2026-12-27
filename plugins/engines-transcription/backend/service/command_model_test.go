package service

import (
	"context"
	"slices"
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

	fileHash := domain.HashContent([]byte(lectureSound))
	if keys, want := listWholeKeys(w.space), []string{fileHash, fileHash + "-" + selected.ID}; !slices.Equal(keys, want) {
		t.Errorf("the transcripts put have the keys %v, want one default and one for the model: %v", keys, want)
	}
}
