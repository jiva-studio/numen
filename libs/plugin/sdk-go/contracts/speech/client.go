package speech

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
)

// TranscribeStream is the frames of one call of speech.transcribe. A reader calls Next until it returns
// false, then reads Err.
type TranscribeStream struct {
	frames connection.Frames
	frame  *TranscribeFrame
	err    error
}

// Transcribe asks the rows of the plugin, in order, to transcribe the recording of request. The core goes
// to the next row only when a row fails before its first frame. The caller closes the stream.
func Transcribe(ctx context.Context, caller connection.Caller, request *TranscribeRequest, priority connection.Priority) (*TranscribeStream, error) {
	payload, err := proto.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("speech: encode %s: %w", OperationTranscribe, err)
	}
	frames, err := caller.Call(ctx, OperationTranscribe, payload, priority)
	if err != nil {
		return nil, err
	}
	return &TranscribeStream{frames: frames}, nil
}

// Next moves to the next frame of the call. It returns false at the end of the call and on an error.
func (s *TranscribeStream) Next() bool {
	if s.err != nil || !s.frames.Next() {
		return false
	}
	frame := &TranscribeFrame{}
	if err := proto.Unmarshal(s.frames.Data(), frame); err != nil {
		s.err = fmt.Errorf("speech: decode a frame of %s: %w", OperationTranscribe, err)
		return false
	}
	s.frame = frame
	return true
}

// Frame is the frame Next moved to.
func (s *TranscribeStream) Frame() *TranscribeFrame { return s.frame }

// Err returns why the call ended: nil after the done frame, the errors of connection.Frames.Err, or the
// error of a frame that is no message of the contract.
func (s *TranscribeStream) Err() error { return errors.Join(s.err, s.frames.Err()) }

// Close ends the stream and cancels the call if it has not ended.
func (s *TranscribeStream) Close() error { return s.frames.Close() }
