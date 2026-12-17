package speech

import (
	"context"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
)

// Transcriber carries out speech.transcribe. It sends the frames of the call in order with send and
// returns the result after the last one. It returns connection.NewTryNextError or connection.NewStopError
// for a call that failed, ctx.Err() for a call that was canceled, and the error of the first send that
// fails.
type Transcriber interface {
	Transcribe(ctx context.Context, call connection.Call, request *TranscribeRequest, send func(*TranscribeFrame) error) (*TranscribeResult, error)
}

// Provide adds speech.transcribe, served by transcriber, to provider and returns it. A nil provider is a
// new one.
func Provide(provider connection.Provider, transcriber Transcriber) connection.Provider {
	if provider == nil {
		provider = connection.Provider{}
	}
	provider[OperationTranscribe] = func(ctx context.Context, call connection.Call, payload []byte, send func([]byte) error) ([]byte, error) {
		request := &TranscribeRequest{}
		if err := proto.Unmarshal(payload, request); err != nil {
			return nil, connection.NewStopError(connection.ReasonInvalidRequest)
		}
		result, err := transcriber.Transcribe(ctx, call, request, func(frame *TranscribeFrame) error {
			data, err := proto.Marshal(frame)
			if err != nil {
				return err
			}
			return send(data)
		})
		if err != nil {
			return nil, err
		}
		return proto.Marshal(result)
	}
	return provider
}
