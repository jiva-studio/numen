package searchquery

import "testing"

func TestDefaultLimitsValues(t *testing.T) {
	got := DefaultLimits()
	want := Limits{
		MaxQueryBytes:          16384,
		MaxConditions:          16,
		MaxConditionBytes:      8192,
		MaxDepth:               32,
		MaxPathPrefixes:        8,
		CandidatesPerCondition: 300,
		MaxCandidates:          1000,
		MaxDocuments:           10000,
		ExactScanChunks:        20000,
		CoarseOversample:       8,
		MaxCoarseCandidates:    4096,
		MergeGapBytes:          200,
		DefaultLimit:           20,
		MaxLimit:               100,
		MaxLinkDepth:           16,
	}
	if got != want {
		t.Errorf("DefaultLimits() = %+v, want %+v", got, want)
	}
}

func TestDefaultStageLimits(t *testing.T) {
	want := StageLimits{RerankWindow: 60, MaxReranked: 300, MaxRerankedBytes: 4096}
	if got := DefaultStageLimits(); got != want {
		t.Errorf("DefaultStageLimits() = %+v, want %+v", got, want)
	}
}
