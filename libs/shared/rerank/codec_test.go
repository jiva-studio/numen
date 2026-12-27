package rerank_test

import (
	"errors"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/shared/rerank"
)

func TestEncodeRequest_WritesTheBytesOfTheMessage(t *testing.T) {
	for name, tc := range map[string]struct {
		instruction, want string
	}{
		"with an instruction": {"Find the notes", "\x0a\x04tide\x12\x0eFind the notes\x1a\x05Ferry\x1a\x00"},
		"with none":           {"", "\x0a\x04tide\x1a\x05Ferry\x1a\x00"},
	} {
		got, err := rerank.EncodeRequest("tide", tc.instruction, []string{"Ferry", ""})
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tc.want {
			t.Errorf("%s: the request is %q, want %q", name, got, tc.want)
		}
	}
}

func TestDecodeResult_ReadsScoresPackedOrInOneFieldEach(t *testing.T) {
	for name, payload := range map[string]string{
		"packed":         "\x0a\x08\x00\x00\x00\x3f\x00\x00\xc0\xbf",
		"one field each": "\x0d\x00\x00\x00\x3f\x0d\x00\x00\xc0\xbf",
	} {
		got, err := rerank.DecodeResult([]byte(payload))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if want := []float64{0.5, -1.5}; !slices.Equal(got, want) {
			t.Errorf("%s: scores %v, want %v", name, got, want)
		}
	}
}

func TestEncodeRequest_RejectsATextThatIsNotUTF8(t *testing.T) {
	_, err := rerank.EncodeRequest("tide", "", []string{"a\xffb"})
	if !errors.Is(err, proto.Error) {
		t.Errorf("error = %v, want the error of proto", err)
	}
}
