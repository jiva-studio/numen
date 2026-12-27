package rerank

import (
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"
)

func TestDecodeResult_RejectsAPayloadThatIsNotAMessage(t *testing.T) {
	for name, payload := range map[string][]byte{
		"a field cut short":       {0x0a, 0x08, 0x00},
		"a score cut short":       {0x0a, 0x03, 0x00, 0x00, 0x00},
		"a number that is no tag": {0x00},
	} {
		_, err := DecodeResult(payload)
		if !errors.Is(err, errResult) || !errors.Is(err, proto.Error) {
			t.Errorf("%s: error = %v, want errResult and the error of proto", name, err)
		}
	}
}
