package transcribe

import (
	"context"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
)

// OpenedModel is a recognizer owned by one transcription.
type OpenedModel interface {
	ports.Recognizer
	Close() error
}

// OpenModel opens the recognizer selected for a transcription.
type OpenModel func(ctx context.Context) (OpenedModel, error)

type modelSelection struct {
	id   string
	open OpenModel
}

func (s modelSelection) getKey(fileHash string) string {
	if s.id == "" {
		return getTranscriptionKey(fileHash)
	}
	return fileHash + "-" + s.id
}

func (t *transcription) openRecognizer(ctx context.Context, selection modelSelection) (ports.Recognizer, func(), error) {
	if selection.open == nil {
		model, err := t.engines(ctx)
		return model, func() {}, err
	}
	model, err := selection.open(ctx)
	if err != nil {
		return nil, nil, err
	}
	return model, func() {
		if err := model.Close(); err != nil {
			t.report("close the transcription model", err)
		}
	}, nil
}
