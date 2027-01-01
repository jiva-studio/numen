package settings

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestSearch_RoundTripsAndResetsToDefaults(t *testing.T) {
	t.Parallel()
	s := NewAppDeclaration().createSearch()
	s.Reranking = []any{map[string]any{"connection": "c1"}}
	s.Numbers["defaultLimit"] = 25
	s.Numbers["maxLimit"] = 73
	s.Numbers["candidatesPerCondition"] = 41
	s.Numbers["maxCandidates"] = 321
	s.Numbers["maxPathPrefixes"] = 7
	s.Numbers["mergeGapBytes"] = 90
	s.Numbers["maxQueryBytes"] = 2048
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
	if limits.DefaultLimit != 25 || limits.MaxLimit != 73 || stages.RerankWindow != 40 {
		t.Fatalf("limits=(%+v), stages=(%+v)", limits, stages)
	}
	if limits.CandidatesPerCondition != 41 || limits.MaxCandidates != 321 || limits.MaxPathPrefixes != 7 ||
		limits.MergeGapBytes != 90 || limits.MaxQueryBytes != 2048 {
		t.Errorf("limits after the round trip = %+v", limits)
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

func TestSearchRejectsInvalidJSONAndTypes(t *testing.T) {
	t.Parallel()
	for _, input := range []string{`{"maxLimit":`, `[]`, `{"reranking":{}}`} {
		var search Search
		if err := search.UnmarshalJSON([]byte(input)); err == nil {
			t.Errorf("UnmarshalJSON(%q) succeeded", input)
		}
	}
}

func TestSearchRejectsNonFiniteNumbersInLimitsAndRows(t *testing.T) {
	t.Parallel()
	for _, search := range []Search{
		{Numbers: map[string]float64{"defaultLimit": math.NaN()}},
		{Reranking: []any{map[string]any{"weight": math.Inf(1)}}},
	} {
		raw, err := search.MarshalJSON()
		var invalid *json.UnsupportedValueError
		if !errors.As(err, &invalid) || raw != nil {
			t.Errorf("MarshalJSON returned %q, %v, want an unsupported value error", raw, err)
		}
	}
}
