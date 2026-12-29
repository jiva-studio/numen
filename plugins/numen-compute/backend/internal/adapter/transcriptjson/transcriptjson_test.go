package transcriptjson_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/transcriptjson"
)

func TestAnAnswerIsReadAsItWasEncoded(t *testing.T) {
	cues := []transcript.Cue{{Text: "The moon pulls the sea.", From: 3100, To: 5750}, {Text: "", From: 5750, To: 6000}}
	raw, err := transcriptjson.Codec{}.EncodeAnswer(cues)
	if err != nil {
		t.Fatal(err)
	}

	got, err := transcriptjson.Codec{}.ParseAnswer(raw)

	if err != nil || !slices.Equal(got, cues) {
		t.Errorf("ParseAnswer = %+v, %v, want %+v", got, err, cues)
	}
}

func TestABrokenAnswerIsAnError(t *testing.T) {
	if cues, err := (transcriptjson.Codec{}).ParseAnswer([]byte("{")); err == nil {
		t.Errorf("ParseAnswer = %+v, want an error", cues)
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
