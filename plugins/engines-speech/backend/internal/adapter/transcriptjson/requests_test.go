package transcriptjson_test

import (
	"maps"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/transcriptjson"
)

func TestParseRequestsReadsWhatEncodeRequestsWrote(t *testing.T) {
	kept := map[string]transcript.Request{"birds/heron.wav": {Language: "ru"}, "birds/ibis.mp3": {Language: "en"}}
	raw, err := transcriptjson.Codec{}.EncodeRequests(kept)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := (transcriptjson.Codec{}).ParseRequests(raw); err != nil || !maps.Equal(got, kept) {
		t.Errorf("ParseRequests = %v, %v, want %v", got, err, kept)
	}
	if _, err := (transcriptjson.Codec{}).ParseRequests([]byte("{")); err == nil {
		t.Error("damaged content was read")
	}
}
