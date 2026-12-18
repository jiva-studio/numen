// Package speechtest carries out the speech.dictate operation a plugin provides for the tests of the plugin, with
// the messages of the contract in place of their encoding.
package speechtest

import (
	"context"
	"errors"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
)

// Dictate asks caller to carry out speech.dictate for request and returns the frames of the call in order, with
// the error the call ended with: nil after the done, or an error of connection.Frames.Err. A caller of
// llmtest.NewCaller answers as the core does for one row.
func Dictate(ctx context.Context, caller connection.Caller, request *speech.DictateRequest) ([]*speech.DictateFrame, error) {
	payload, err := proto.Marshal(request)
	if err != nil {
		return nil, err
	}
	frames, err := caller.Call(ctx, speech.OperationDictate, payload, connection.PriorityInteractive)
	if err != nil {
		return nil, err
	}
	var heard []*speech.DictateFrame
	for frames.Next() {
		frame := &speech.DictateFrame{}
		if err := proto.Unmarshal(frames.Data(), frame); err != nil {
			return heard, errors.Join(err, frames.Close())
		}
		heard = append(heard, frame)
	}
	return heard, errors.Join(frames.Err(), frames.Close())
}
