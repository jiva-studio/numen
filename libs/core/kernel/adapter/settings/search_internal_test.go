package settings

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSearch_RoundTripsAndResetsToDefaults(t *testing.T) {
	t.Parallel()
	s := NewAppDeclaration().createSearch()
	s.Reranking = []any{map[string]any{"connection": "c1"}}
	s.Numbers["defaultLimit"] = 25
	s.Numbers["maxLimit"] = 100
	s.Numbers["rerankWindow"] = 40

	encoded, err := json.Marshal(&s)
	if err != nil {
		t.Fatalf("MarshalJSON: %v", err)
	}
	if !strings.Contains(string(encoded), `"reranking"`) || !strings.Contains(string(encoded), `"defaultLimit":25`) {
		t.Fatalf("encoded = %s", encoded)
	}

	var decoded Search
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if len(decoded.Reranking) != 1 || decoded.Numbers["defaultLimit"] != 25 || decoded.Numbers["rerankWindow"] != 40 {
		t.Fatalf("decoded = %+v", decoded)
	}

	limits, stages := decoded.GetLimits()
	if limits.DefaultLimit != 25 || limits.MaxLimit != 100 || stages.RerankWindow != 40 {
		t.Fatalf("limits=(%+v), stages=(%+v)", limits, stages)
	}

	// reset clears reranking and restores numeric default.
	decoded.reset(keyReranking, 0)
	if decoded.Reranking != nil {
		t.Fatalf("reset reranking should nil slice, got %v", decoded.Reranking)
	}
	decoded.reset("search.defaultLimit", NewAppDeclaration().getNumber("search.defaultLimit"))
	if decoded.Numbers["defaultLimit"] != NewAppDeclaration().createSearch().Numbers["defaultLimit"] {
		t.Fatalf("reset defaultLimit = %v, want %v", decoded.Numbers["defaultLimit"], NewAppDeclaration().createSearch().Numbers["defaultLimit"])
	}

	// Invalid JSON fails UnmarshalJSON.
	if err := decoded.UnmarshalJSON([]byte(`{"defaultLimit":"bad"}`)); err == nil {
		t.Fatalf("invalid number should fail UnmarshalJSON")
	}
}
