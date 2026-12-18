package transcriptjson_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/transcriptjson"
)

func TestASelectorNamesTheSpanInSeconds(t *testing.T) {
	got, err := transcriptjson.Codec{}.EncodeSelector(1500, 4200)
	if err != nil {
		t.Fatal(err)
	}

	if want := `{"t":[1.5,4.2]}`; string(got) != want {
		t.Errorf("EncodeSelector = %s, want %s", got, want)
	}
}
