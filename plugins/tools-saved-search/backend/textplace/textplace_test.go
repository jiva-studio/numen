package textplace

import "testing"

func TestGetSelectorDiscardsPartialResultsOfABrokenSelector(t *testing.T) {
	for _, raw := range []string{"", `{"page":4,"t":"invalid"}`} {
		if got := GetSelector(raw); !got.IsEmpty() || got.T != nil {
			t.Errorf("GetSelector(%q) = %+v, want an empty selector", raw, got)
		}
	}
}
