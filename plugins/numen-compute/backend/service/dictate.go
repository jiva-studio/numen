package service

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/speechlanguage"
)

// languageRetryAfter is short, so a dictation in another language reaches the server.
const languageRetryAfter = time.Second

// Dictate recognizes the speech of the audio session the request names on the Compute server and sends its text
// as the server recognizes it.
func (p *provider) Dictate(ctx context.Context, _ connection.Call, request *speech.DictateRequest, send func(*speech.DictateFrame) error) error {
	var sendErr error
	err := p.dictate.Dictate(ctx, dictation.Request{SourceID: request.GetSourceId(), Language: cmp.Or(request.GetLanguage(), p.language())}, func(heard dictation.Transcript) error {
		sendErr = send(&speech.DictateFrame{Text: heard.Text, IsFinal: heard.IsFinal})
		return sendErr
	})
	switch {
	case err == nil:
		return nil
	case sendErr != nil:
		return sendErr
	case errors.Is(err, speechlanguage.ErrUnsupported):
		return connection.NewTryNextError(connection.ReasonInvalidRequest, languageRetryAfter)
	case errors.Is(err, dictation.ErrNoAudio), errors.Is(err, dictation.ErrUnsupportedFormat):
		return connection.NewStopError(connection.ReasonInvalidRequest)
	}
	return p.getFailure(ctx, err)
}
