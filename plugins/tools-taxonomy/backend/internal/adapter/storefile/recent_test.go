package storefile_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/internal/adapter/storefile"
)

func TestTheRecentTagsAreEncodedAndDecoded(t *testing.T) {
	encoded, err := storefile.Recent{}.Encode([]string{"Port", "Sea"})
	if err != nil {
		t.Fatal(err)
	}
	if got := (storefile.Recent{}).Decode(encoded); !slices.Equal(got, []string{"Port", "Sea"}) {
		t.Fatalf("Decode(Encode) = %q, want [Port Sea]", got)
	}
	if got := (storefile.Recent{}).Decode([]byte(`["Port", 123]`)); got != nil {
		t.Fatalf("Decode(invalid element) = %q, want nil", got)
	}
}
