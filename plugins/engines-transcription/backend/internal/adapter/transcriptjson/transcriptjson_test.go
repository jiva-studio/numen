package transcriptjson_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
)

func TestParseStateReadsWhatEncodeStateEncoded(t *testing.T) {
	want := transcript.State{MS: 61000, SegmentCount: 2048, Failure: "the model crashed"}

	raw, err := transcriptjson.Codec{}.EncodeState(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := transcriptjson.Codec{}.ParseState(raw)
	if err != nil {
		t.Fatal(err)
	}

	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestAStateKeepsTheNamesOfItsKeys(t *testing.T) {
	raw, err := transcriptjson.Codec{}.EncodeState(transcript.State{MS: 500, SegmentCount: 10, Failure: "the model crashed"})
	if err != nil {
		t.Fatal(err)
	}

	if want := `{"ms":500,"segments":10,"failure":"the model crashed"}`; string(raw) != want {
		t.Errorf("EncodeState = %s, want %s", raw, want)
	}
}

func TestParseStateRefusesInvalidJSON(t *testing.T) {
	if _, err := (transcriptjson.Codec{}).ParseState([]byte("{broken")); err == nil {
		t.Fatal("ParseState accepted invalid JSON")
	}
}

func TestASelectorNamesTheSpanInSeconds(t *testing.T) {
	got, err := transcriptjson.Codec{}.EncodeSelector(1500, 4200)
	if err != nil {
		t.Fatal(err)
	}

	if want := `{"t":[1.5,4.2]}`; string(got) != want {
		t.Errorf("EncodeSelector = %s, want %s", got, want)
	}
}
