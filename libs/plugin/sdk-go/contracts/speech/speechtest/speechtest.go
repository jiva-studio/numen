// Package speechtest carries out the speech.transcribe operation a plugin provides for the tests of the
// plugin, with the messages of the contract in place of their encoding.
package speechtest

import (
	"context"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
)

// Transcribe asks the speech.transcribe operation of provider for the recording of request, and returns
// the frames it sent in order with its result.
func Transcribe(
	ctx context.Context, provider connection.Provider, call connection.Call, request *speech.TranscribeRequest,
) ([]*speech.TranscribeFrame, *speech.TranscribeResult, error) {
	served, isServed := provider[speech.OperationTranscribe]
	if !isServed {
		return nil, nil, fmt.Errorf("speechtest: the provider does not serve %s", speech.OperationTranscribe)
	}
	payload, err := proto.Marshal(request)
	if err != nil {
		return nil, nil, err
	}
	var frames []*speech.TranscribeFrame
	done, err := served(ctx, call, payload, func(data []byte) error {
		frame := &speech.TranscribeFrame{}
		if err := proto.Unmarshal(data, frame); err != nil {
			return err
		}
		frames = append(frames, frame)
		return nil
	})
	if err != nil {
		return frames, nil, err
	}
	result := &speech.TranscribeResult{}
	if err := proto.Unmarshal(done, result); err != nil {
		return frames, nil, err
	}
	return frames, result, nil
}
