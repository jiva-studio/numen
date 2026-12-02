package recentfile_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/domain/recentfile"
)

func TestParseAndEncode(t *testing.T) {
	encoded, err := recentfile.Encode([]string{"Port", "Sea"})
	if err != nil {
		t.Fatal(err)
	}
	if got := recentfile.Parse(encoded); !slices.Equal(got, []string{"Port", "Sea"}) {
		t.Fatalf("Parse(Encode) = %q, want [Port Sea]", got)
	}
	if got := recentfile.Parse([]byte(`["Port", 123]`)); got != nil {
		t.Fatalf("Parse(invalid element) = %q, want nil", got)
	}
}
