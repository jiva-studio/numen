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

// Transcribe asks the speech.transcribe operation of provider for the segments of the recording of request.
func Transcribe(ctx context.Context, provider connection.Provider, call connection.Call, request *speech.TranscribeRequest) (*speech.TranscribeResult, error) {
	served, isServed := provider[speech.OperationTranscribe]
	if !isServed {
		return nil, fmt.Errorf("speechtest: the provider does not serve %s", speech.OperationTranscribe)
	}
	payload, err := proto.Marshal(request)
	if err != nil {
		return nil, err
	}
	done, err := served(ctx, call, payload, func([]byte) error {
		return fmt.Errorf("speechtest: %s sends no data frames", speech.OperationTranscribe)
	})
	if err != nil {
		return nil, err
	}
	result := &speech.TranscribeResult{}
	if err := proto.Unmarshal(done, result); err != nil {
		return nil, err
	}
	return result, nil
}
