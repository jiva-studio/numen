package rerank

import (
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"
)

func TestDecodeResultWrapsSentinelAndProtoError(t *testing.T) {
	_, err := DecodeResult([]byte{0x00})
	if err == nil {
		t.Fatal("no error for a malformed payload")
	}
	if !errors.Is(err, errResult) {
		t.Errorf("error does not wrap errResult: %v", err)
	}
	if !errors.Is(err, proto.Error) {
		t.Errorf("error does not wrap proto.Error: %v", err)
	}
}
