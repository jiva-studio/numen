package service

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/dictate"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/model"
)

// detectedName is the name of the one connection a device with the speech library has.
const detectedName = "On this device"

// retryAfter is short: the language of the next dictation may be another one, and a download ends within minutes. An
// unavailable answer with it is a model that is downloading.
const retryAfter = time.Second

// provider answers speech.dictate and connections.detected.
type provider struct {
	dictate     *dictate.Dictate
	isAvailable func() bool
	getLanguage func() string
	report      func(what string, err error)
}

func (p *provider) newOperations() connection.Provider {
	operations := contract.Provide(nil, p)
	operations[connection.OperationDetected] = connection.ServeDetected(p.detectConnections)
	return operations
}

func (p *provider) detectConnections(context.Context, connection.Call) ([]connection.DetectedConnection, error) {
	if !p.isAvailable() {
		return nil, nil
	}
	return []connection.DetectedConnection{{Name: detectedName, Fields: map[string]string{}, Path: ""}}, nil
}

// Dictate recognizes the speech of the audio session the request names and sends its text as it is recognized.
func (p *provider) Dictate(ctx context.Context, _ connection.Call, request *contract.DictateRequest, send func(*contract.DictateFrame) error) error {
	var sendErr error
	err := p.dictate.Dictate(ctx, request.GetSourceId(), cmp.Or(request.GetLanguage(), p.getLanguage()), func(phrase speech.Phrase) error {
		sendErr = send(&contract.DictateFrame{Text: phrase.Text, IsFinal: phrase.IsFinal, OpenText: phrase.OpenText})
		return sendErr
	})
	switch {
	case err == nil:
		return nil
	case sendErr != nil:
		return sendErr
	case ctx.Err() != nil:
		return ctx.Err()
	}
	p.report("dictate", err)
	switch {
	case errors.Is(err, language.ErrUnsupported), errors.Is(err, dictate.ErrUnsupportedFormat):
		return connection.NewTryNextError(connection.ReasonInvalidRequest, retryAfter)
	case errors.Is(err, model.ErrMissing):
		return connection.NewTryNextError(connection.ReasonUnavailable, retryAfter)
	case errors.Is(err, dictate.ErrNoAudio):
		return connection.NewStopError(connection.ReasonInvalidRequest)
	}
	return connection.NewTryNextError(connection.ReasonUnavailable, 0)
}
