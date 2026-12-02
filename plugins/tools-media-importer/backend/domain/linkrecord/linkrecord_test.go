package linkrecord

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

func TestEncodeAndDecodeRoundTrip(t *testing.T) {
	want := Record{
		Address:    "https://example.com/post",
		Title:      "A Title",
		Producer:   "article",
		Downloader: "go-readability",
		Kind:       domain.TextKind("article"),
	}
	raw, err := Encode(want)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	got, err := Decode(raw)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if got != want {
		t.Errorf("Decode(Encode) = %+v, want %+v", got, want)
	}
}

func TestDecodeRejectsInvalidJSON(t *testing.T) {
	if _, err := Decode([]byte("{invalid")); err == nil {
		t.Fatal("Decode(invalid JSON) returned nil error")
	}
}
