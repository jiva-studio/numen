package searchquery

import "testing"

func TestMergePreservesAnEnclosingRangeAndUsesTheEarliestRoundedTie(t *testing.T) {
	results := []SearchResult{
		{Start: 35, Length: 10, Score: new(0.8004), Text: "later", Chunks: []ChunkRange{{Start: 35, Length: 10}}},
		{Start: 20, Length: 100, Score: new(0.8001), Text: "earlier", Chunks: []ChunkRange{{Start: 20, Length: 100}}},
		{Start: 130, Length: 5, Text: "gap", Chunks: []ChunkRange{{Start: 130, Length: 5}}},
		{Start: 146, Length: 4, Text: "separate", Chunks: []ChunkRange{{Start: 146, Length: 4}}},
	}
	merged := Merge(results, 10)
	if len(merged) != 2 || merged[0].Start != 20 || merged[0].Length != 115 || merged[0].Text != "earlier" ||
		len(merged[0].Chunks) != 3 || merged[1].Text != "separate" {
		t.Errorf("merged = %+v", merged)
	}
	if results[0].Start != 35 || results[1].Start != 20 {
		t.Errorf("input order changed: %+v", results)
	}
}

func TestMergeKeepsTheTextOfTheBestChunkAndTheHighestScores(t *testing.T) {
	results := []SearchResult{
		{
			Start: 100, Length: 50, Score: new(0.5), MeaningScore: new(0.4), WordScore: new(0.2),
			Text: "second", Chunks: []ChunkRange{{Start: 100, Length: 50}},
		},
		{
			Start: 0, Length: 50, Score: new(0.8), MeaningScore: new(0.7), WordScore: new(0.9),
			Text: "first", Chunks: []ChunkRange{{Start: 0, Length: 50}},
		},
		{
			Start: 200, Length: 10, Score: new(0.95), MeaningScore: new(0.9), WordScore: new(0.1),
			Text: "best", Chunks: []ChunkRange{{Start: 200, Length: 10}},
		},
		{
			Start: 261, Length: 20, Score: new(0.3),
			Text: "solo", Chunks: []ChunkRange{{Start: 261, Length: 20}},
		},
	}

	merged := Merge(results, 50)
	if len(merged) != 2 {
		t.Fatalf("Merge len = %d, want 2: %+v", len(merged), merged)
	}
	g0 := merged[0]
	if g0.Start != 0 || g0.Length != 210 || g0.Text != "best" {
		t.Errorf("merged[0] = {Start:%d Length:%d Text:%q}, want {0 210 best}", g0.Start, g0.Length, g0.Text)
	}
	if *g0.Score != 0.95 || *g0.MeaningScore != 0.9 || *g0.WordScore != 0.9 {
		t.Errorf("merged[0] scores = (%v, %v, %v), want (0.95, 0.9, 0.9)", *g0.Score, *g0.MeaningScore, *g0.WordScore)
	}
	if len(g0.Chunks) != 3 || g0.Chunks[0].Start != 0 || g0.Chunks[1].Start != 100 || g0.Chunks[2].Start != 200 {
		t.Errorf("merged[0].Chunks = %+v, want sorted [0, 100, 200]", g0.Chunks)
	}
	if merged[1].Start != 261 || merged[1].Text != "solo" {
		t.Errorf("merged[1] = %+v, want solo at 261", merged[1])
	}
}
