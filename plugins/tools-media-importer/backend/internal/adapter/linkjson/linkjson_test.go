package linkjson_test

import (
	"math"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/linkrecord"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/selector"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/linkjson"
)

func TestARecordIsDecodedAsItWasEncoded(t *testing.T) {
	want := linkrecord.Record{
		Address:    "https://example.com/post",
		Title:      "A Title",
		Producer:   "article",
		Downloader: "go-readability",
		Kind:       domain.TextKind("article"),
	}
	raw, err := linkjson.Codec{}.EncodeRecord(want)
	if err != nil {
		t.Fatalf("EncodeRecord: %v", err)
	}
	got, err := linkjson.Codec{}.DecodeRecord(raw)
	if err != nil {
		t.Fatalf("DecodeRecord: %v", err)
	}
	if got != want {
		t.Errorf("DecodeRecord(EncodeRecord) = %+v, want %+v", got, want)
	}
}

func TestARecordOfInvalidJSONIsRejected(t *testing.T) {
	if _, err := (linkjson.Codec{}).DecodeRecord([]byte("{invalid")); err == nil {
		t.Fatal("DecodeRecord(invalid JSON) returned nil error")
	}
}

func TestATimeSelectorIsEncodedAsTheKeysItHolds(t *testing.T) {
	got, err := linkjson.Codec{}.EncodeTime(selector.Time{T: []float64{1.5, 4.25}})
	if err != nil {
		t.Fatalf("EncodeTime: %v", err)
	}
	if string(got) != `{"t":[1.5,4.25]}` {
		t.Errorf("EncodeTime = %q, want %q", got, `{"t":[1.5,4.25]}`)
	}

	empty, err := linkjson.Codec{}.EncodeTime(selector.Time{})
	if err != nil {
		t.Fatalf("EncodeTime(empty): %v", err)
	}
	if string(empty) != `{}` {
		t.Errorf("EncodeTime(empty) = %q, want %q", empty, `{}`)
	}
}

func TestATimeSelectorOfNaNIsRejected(t *testing.T) {
	if _, err := (linkjson.Codec{}).EncodeTime(selector.Time{T: []float64{math.NaN()}}); err == nil {
		t.Fatal("EncodeTime(NaN) returned nil error")
	}
}
