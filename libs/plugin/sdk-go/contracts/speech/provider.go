package speech

import (
	"context"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
)

// Dictater carries out speech.dictate. It sends the frames of the call in order with send and returns once the
// session is closed and its speech is sent. It returns connection.NewTryNextError or connection.NewStopError for a
// call that failed, ctx.Err() for a call that was canceled, and the error of the first send that fails.
type Dictater interface {
	Dictate(ctx context.Context, call connection.Call, request *DictateRequest, send func(*DictateFrame) error) error
}

// Provide adds speech.dictate, served by dictater, to provider and returns it. A nil provider is a new one. The
// done payload of the operation is empty.
func Provide(provider connection.Provider, dictater Dictater) connection.Provider {
	if provider == nil {
		provider = connection.Provider{}
	}
	provider[OperationDictate] = func(ctx context.Context, call connection.Call, payload []byte, send func([]byte) error) ([]byte, error) {
		request := &DictateRequest{}
		if err := proto.Unmarshal(payload, request); err != nil {
			return nil, connection.NewStopError(connection.ReasonInvalidRequest)
		}
		err := dictater.Dictate(ctx, call, request, func(frame *DictateFrame) error {
			data, err := proto.Marshal(frame)
			if err != nil {
				return err
			}
			return send(data)
		})
		return nil, err
	}
	return provider
}
