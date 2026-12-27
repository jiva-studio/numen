package searchquery

import (
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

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

func TestSuggestNameAndStageBoundaries(t *testing.T) {
	cat := Catalog{
		Functions: []Function{
			{Name: "meaning"},
			{Name: "heading"},
			{Name: "top", IsStage: true},
			{Name: "rerank", IsStage: true},
		},
	}

	// Transposition (distance 1): "meainng" -> "meaning"
	if got, ok := SuggestName("meainng", cat); !ok || got != "meaning" {
		t.Errorf("SuggestName(meainng) = (%q, %v), want (meaning, true)", got, ok)
	}
	// Distance 2 with length 5 (2*2 < 5): "meanx" -> distance 2 from "meaning" is 3, try "meanin" (d=1), "meani" (d=2, len=5 -> 4<5 true)
	if got, ok := SuggestName("meani", cat); !ok || got != "meaning" {
		t.Errorf("SuggestName(meani) = (%q, %v), want (meaning, true)", got, ok)
	}
	// Boundary: distance 2 with length 4 (2*2 >= 4 -> false)
	if got, ok := SuggestName("mean", cat); ok {
		t.Errorf("SuggestName(mean) = (%q, %v), want false", got, ok)
	}
	// Stage is not suggested by SuggestName, and non-stage is not suggested by SuggestStage.
	if got, ok := SuggestName("reran", cat); ok {
		t.Errorf("SuggestName(reran) = (%q, %v), want false", got, ok)
	}
	if got, ok := SuggestStage("reran", cat); !ok || got != "rerank" {
		t.Errorf("SuggestStage(reran) = (%q, %v), want (rerank, true)", got, ok)
	}
	if got, ok := SuggestStage("meainng", cat); ok {
		t.Errorf("SuggestStage(meainng) = (%q, %v), want false", got, ok)
	}
	// Distance > 2 rejected even for long string.
	if got, ok := SuggestName("xxxxxxxxx", cat); ok {
		t.Errorf("SuggestName(xxxxxxxxx) = (%q, %v), want false", got, ok)
	}
	// Empty input and exact match distance 0.
	if d := getDistance([]rune(""), []rune("abc")); d != 3 {
		t.Errorf("getDistance('', 'abc') = %d, want 3", d)
	}
	if d := getDistance([]rune("abc"), []rune("")); d != 3 {
		t.Errorf("getDistance('abc', '') = %d, want 3", d)
	}
	if d := getDistance([]rune("ab"), []rune("ba")); d != 1 {
		t.Errorf("getDistance('ab', 'ba') = %d, want 1", d)
	}
}

func TestMergeBoundariesAndScoreSelection(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	results := []SearchResult{
		{
			Start: 100, Length: 50, Score: f(0.5), MeaningScore: f(0.4), WordScore: f(0.2),
			Text: "second", Chunks: []ChunkRange{{Start: 100, Length: 50}},
		},
		{
			Start: 0, Length: 50, Score: f(0.8), MeaningScore: f(0.7), WordScore: f(0.9),
			Text: "first", Chunks: []ChunkRange{{Start: 0, Length: 50}},
		},
		// Exact boundary: prev groupEnd = 150, gapBytes = 50 -> Start = 200 MUST merge (200 <= 150+50).
		{
			Start: 200, Length: 10, Score: f(0.95), MeaningScore: f(0.9), WordScore: f(0.1),
			Text: "best", Chunks: []ChunkRange{{Start: 200, Length: 10}},
		},
		// Separate group: Start = 261 > 210 + 50.
		{
			Start: 261, Length: 20, Score: f(0.3),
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

func TestPropertyMatchAndNumberComparisonBoundaries(t *testing.T) {
	zone := time.UTC
	if !IsPropertyMatch(PropertyValue{Kind: PropertyNull}, ComparisonPresent, nil, zone) {
		t.Error("ComparisonPresent should always be true")
	}
	if IsPropertyMatch(PropertyValue{Kind: PropertyString, Text: "a"}, ComparisonEqual, nil, zone) {
		t.Error("empty operands should return false")
	}
	// Null equality vs non-null.
	if !IsPropertyMatch(PropertyValue{Kind: PropertyNull}, ComparisonEqual, []Value{{Kind: ValueNull}}, zone) {
		t.Error("null == null should be true")
	}
	if IsPropertyMatch(PropertyValue{Kind: PropertyNull}, ComparisonContains, []Value{{Kind: ValueNull}}, zone) {
		t.Error("null contains null should be false")
	}
	// Bool equality.
	if !IsPropertyMatch(PropertyValue{Kind: PropertyBool, Bool: true}, ComparisonEqual, []Value{{Kind: ValueBool, Bool: true}}, zone) {
		t.Error("true == true should be true")
	}
	if IsPropertyMatch(PropertyValue{Kind: PropertyBool, Bool: true}, ComparisonEqual, []Value{{Kind: ValueBool, Bool: false}}, zone) {
		t.Error("true == false should be false")
	}
	// Map and List equal nothing; List supports Contains and In.
	listVal := PropertyValue{Kind: PropertyList, Items: []PropertyValue{{Kind: PropertyString, Text: "x"}, {Kind: PropertyInt, Int: 5}}}
	if IsPropertyMatch(listVal, ComparisonEqual, []Value{{Kind: ValueString, Text: "x"}}, zone) {
		t.Error("list == 'x' should be false")
	}
	if IsPropertyMatch(PropertyValue{Kind: PropertyMap}, ComparisonEqual, []Value{{Kind: ValueNull}}, zone) {
		t.Error("map == null should be false")
	}
	if !IsPropertyMatch(listVal, ComparisonContains, []Value{{Kind: ValueString, Text: "x"}}, zone) {
		t.Error("list contains 'x' should be true")
	}
	if !IsPropertyMatch(listVal, ComparisonIn, []Value{{Kind: ValueInt, Int: 5}}, zone) {
		t.Error("list in [5] should be true")
	}
	if !IsPropertyMatch(PropertyValue{Kind: PropertyString, Text: "a"}, ComparisonIn, []Value{{Kind: ValueString, Text: "a"}}, zone) {
		t.Error("scalar 'a' in ['a'] should be true")
	}
	// String compared with invalid date vs valid date.
	day := time.Date(2026, 6, 1, 0, 0, 0, 0, zone)
	if IsPropertyMatch(PropertyValue{Kind: PropertyString, Text: "not-a-date"}, ComparisonGreater, []Value{{Kind: ValueTime, Time: day}}, zone) {
		t.Error("invalid date string should not match")
	}
	if !IsPropertyMatch(PropertyValue{Kind: PropertyString, Text: "2026-06-02"}, ComparisonGreater, []Value{{Kind: ValueTime, Time: day}}, zone) {
		t.Error("2026-06-02 > 2026-06-01 should be true")
	}
	// Number comparisons: int vs double, double vs int, double vs double, NaN, overflow/underflow, fractional.
	if !IsPropertyMatch(PropertyValue{Kind: PropertyInt, Int: 5}, ComparisonLess, []Value{{Kind: ValueDouble, Double: 5.5}}, zone) {
		t.Error("5 < 5.5 should be true")
	}
	if !IsPropertyMatch(PropertyValue{Kind: PropertyDouble, Double: 5.5}, ComparisonGreater, []Value{{Kind: ValueInt, Int: 5}}, zone) {
		t.Error("5.5 > 5 should be true")
	}
	if !IsPropertyMatch(PropertyValue{Kind: PropertyDouble, Double: 2.5}, ComparisonLess, []Value{{Kind: ValueDouble, Double: 3.5}}, zone) {
		t.Error("2.5 < 3.5 should be true")
	}
	if got := compareWholeToFraction(1, math.NaN()); got != 1 {
		t.Errorf("compareWholeToFraction(1, NaN) = %d, want 1", got)
	}
	if got := compareWholeToFraction(1, maxInt64AsFloat); got != -1 {
		t.Errorf("compareWholeToFraction(1, maxInt64AsFloat) = %d, want -1", got)
	}
	if got := compareWholeToFraction(1, -maxInt64AsFloat*2); got != 1 {
		t.Errorf("compareWholeToFraction(1, -2*max) = %d, want 1", got)
	}
	if got := compareWholeToFraction(5, 5.0); got != 0 {
		t.Errorf("compareWholeToFraction(5, 5.0) = %d, want 0", got)
	}
	if got := compareWholeToFraction(5, 4.9); got != 1 {
		t.Errorf("compareWholeToFraction(5, 4.9) = %d, want 1", got)
	}
	if !IsHeadingMatch("  Intro ", "intro") || IsHeadingMatch("Intro", "Outro") {
		t.Error("IsHeadingMatch failed")
	}
}

func TestScopesEvaluationRerankAndSets(t *testing.T) {
	// Scope: multiple occurrences of one condition with OR prefixes, source kinds, set indexes, and FoundPaths intersection.
	prefixA := Node{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafPathPrefix, Prefix: "a/"}}
	prefixB := Node{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafPathPrefix, Prefix: "b/"}}
	kindNote := Node{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafKindIn, Kinds: []string{"note"}}}
	set0 := Node{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafSet, SetIndex: 0}}
	fn0 := Node{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafFunction, CallIndex: 0}}
	fn1 := Node{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafFunction, CallIndex: 1}}
	cond0 := Node{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafMeaning, ConditionIndex: 0}}

	q := Query{
		Conditions: []Condition{{IsMeaning: true, IsPositive: true, Text: "alpha"}, {IsMeaning: true, IsPositive: false, Text: "beta"}},
		Root: Node{
			Operator: OperatorOr,
			Children: []Node{
				{Operator: OperatorAnd, Children: []Node{prefixA, kindNote, set0, fn0, fn1, cond0}},
				{Operator: OperatorAnd, Children: []Node{prefixB, kindNote, fn0, cond0}},
			},
		},
	}
	found := FoundPaths{
		0: {"a/1.md", "b/2.md"},
		1: {"a/1.md"},
	}
	scopes := GetScopes(q, found)
	if len(scopes) != 2 {
		t.Fatalf("GetScopes len = %d, want 2", len(scopes))
	}
	if scopes[0].IsEveryDocument() {
		t.Error("scopes[0] should not be every document")
	}
	if !slices.Equal(scopes[0].PathPrefixes, []string{"a/", "b/"}) {
		t.Errorf("scopes[0].PathPrefixes = %v, want [a/ b/]", scopes[0].PathPrefixes)
	}
	if !slices.Equal(scopes[0].SourceKinds, []domain.SourceKind{GetSourceKind("note")}) {
		t.Errorf("scopes[0].SourceKinds = %v", scopes[0].SourceKinds)
	}
	if !scopes[0].IsWithinPaths || !slices.Equal(scopes[0].Paths, []string{"a/1.md", "b/2.md"}) {
		t.Errorf("scopes[0].Paths = (%v, %v)", scopes[0].Paths, scopes[0].IsWithinPaths)
	}
	// Condition 1 never occurs positively -> every document.
	if !scopes[1].IsEveryDocument() {
		t.Error("scopes[1] should be every document")
	}

	// GetDocumentScope on an AND root with nested AND set leaf and OR prefixes.
	docQ := Query{
		Root: Node{
			Operator: OperatorAnd,
			Children: []Node{
				{Operator: OperatorOr, Children: []Node{prefixA, prefixB}},
				{Operator: OperatorAnd, Children: []Node{set0}},
				fn0,
				fn1,
				cond0,
			},
		},
	}
	docScope := GetDocumentScope(docQ, found)
	if !slices.Equal(docScope.PathPrefixes, []string{"a/", "b/"}) || !slices.Equal(docScope.SetIndexes, []int{0}) {
		t.Errorf("docScope = %+v", docScope)
	}
	if !docScope.IsWithinPaths || !slices.Equal(docScope.Paths, []string{"a/1.md"}) {
		t.Errorf("docScope.Paths = (%v, %v), want [a/1.md]", docScope.Paths, docScope.IsWithinPaths)
	}

	// Evaluate: positive meaning, negated meaning closer vs not closer, words, OperatorNot, out-of-range index.
	f := func(v float64) *float64 { return &v }
	conds := []Condition{
		{IsMeaning: true, IsPositive: true},
		{IsMeaning: true, IsPositive: false},
		{IsMeaning: false, IsPositive: true},
	}
	root := Node{
		Operator: OperatorAnd,
		Children: []Node{
			{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafMeaning, ConditionIndex: 0}},
			{Operator: OperatorLeaf, IsNegated: true, Leaf: Leaf{Kind: LeafMeaning, ConditionIndex: 1}},
			{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafWords, ConditionIndex: 2}},
		},
	}
	out1 := Evaluate(root, conds, []ConditionScore{
		{Similarity: f(0.8)},
		{Similarity: f(0.7)}, // reached floor 0.5, but NOT closer than positive 0.8 -> passes!
		{IsMatch: true, WordScore: f(0.6)},
	}, 0.5, Document{})
	if !out1.IsMatch || *out1.MeaningScore != 0.8 || *out1.WordScore != 0.6 {
		t.Errorf("Evaluate pass case = %+v", out1)
	}
	out2 := Evaluate(root, conds, []ConditionScore{
		{Similarity: f(0.8)},
		{Similarity: f(0.9)}, // closer than positive 0.8 -> fails!
		{IsMatch: true, WordScore: f(0.6)},
	}, 0.5, Document{})
	if out2.IsMatch {
		t.Error("Evaluate negated closer case should not match")
	}
	if Evaluate(Node{Operator: OperatorNot}, nil, nil, 0.5, Document{}).IsMatch {
		t.Error("Evaluate(OperatorNot) should not match")
	}
	if Evaluate(Node{Operator: OperatorLeaf, Leaf: Leaf{Kind: LeafMeaning, ConditionIndex: 99}}, nil, nil, 0.5, Document{}).IsMatch {
		t.Error("Evaluate out-of-range condition should not match")
	}

	// Rerank helpers.
	re := &RerankError{Failures: []RerankFailure{{ConnectionName: "c1", Reason: "timeout"}, {ConnectionName: "c2", Reason: "500"}}}
	if !strings.Contains(re.Error(), "c1: timeout; c2: 500") {
		t.Errorf("RerankError.Error() = %q", re.Error())
	}
	if got := GetDefaultRerankQuery(q); got != "alpha" {
		t.Errorf("GetDefaultRerankQuery = %q, want alpha", got)
	}
	// TruncateText on multi-byte UTF-8 rune ("привет" = 12 bytes, truncating at 3 bytes cuts to 2 bytes = "п").
	if got := TruncateText("привет", 3); got != "п" {
		t.Errorf("TruncateText('привет', 3) = %q, want 'п'", got)
	}
	if got := TruncateText("abc", 5); got != "abc" {
		t.Errorf("TruncateText('abc', 5) = %q, want 'abc'", got)
	}
	sr := SearchResults{
		Results: []SearchResult{
			{Document: Document{Path: "a.md"}, Chunks: []ChunkRange{{Start: 20}, {Start: 5}}},
			{Document: Document{Path: "b.md"}},
			{Document: Document{Path: "c.md"}},
		},
	}
	units := SelectRerankUnits(sr, 2, 10)
	if len(units) != 3 || units[0] != (RerankUnit{0, 1}) || units[1] != (RerankUnit{0, 0}) || units[2] != (RerankUnit{1, -1}) {
		t.Errorf("SelectRerankUnits = %+v", units)
	}
	capped := SelectRerankUnits(sr, 2, 2)
	if len(capped) != 2 {
		t.Errorf("SelectRerankUnits capped len = %d, want 2", len(capped))
	}
	applied := ApplyRerank(sr, 2, units, []float64{0.2, 0.9, 0.5})
	if applied.ScoreKind != ScoreRerank || len(applied.Results) != 2 || applied.Results[0].Document.Path != "a.md" || *applied.Results[0].RerankScore != 0.9 {
		t.Errorf("ApplyRerank = %+v", applied)
	}

	// Sets normalizer: empty key, empty heading, invalid date operand, dedup, MaxConditions limit.
	n := &normalizer{limits: Limits{MaxConditions: 1}, zone: time.UTC}
	n.addSet(RawLeaf{Function: FunctionHasHeading, Text: "  "}, true)
	n.addSet(RawLeaf{Function: FunctionHasProperty, Key: "  "}, true)
	n.addSet(RawLeaf{Function: FunctionProperty, Key: "due", Operands: []Value{{Kind: ValueDate, Text: "bad-date"}}}, false)
	// Dedup same set upgrades IsPositive to true.
	idx := n.addSet(RawLeaf{Function: FunctionProperty, Key: "due", Operands: []Value{{Kind: ValueDate, Text: "bad-date"}}}, true)
	if idx != 0 || !n.sets[0].IsPositive {
		t.Errorf("dedup set = (idx=%d, pos=%v), want (0, true)", idx, n.sets[0].IsPositive)
	}
	// Exceed MaxConditions = 1.
	n.addSet(RawLeaf{Function: FunctionHasHeading, Text: "Intro"}, true)
	if len(n.problems) < 4 {
		t.Errorf("expected at least 4 problems (empty heading, empty key, bad date, max sets), got %+v", n.problems)
	}
}
