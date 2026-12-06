package tokenizer

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func toUint32(n int) uint32 {
	if n < 0 {
		return 0
	}
	if n > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(n)
}

func makeStep(t *testing.T, raw string) step {
	t.Helper()
	var s step
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatalf("unmarshal step %s: %v", raw, err)
	}
	return s
}

func TestNormalizerErrorsAndStripLeft(t *testing.T) {
	badSteps := []string{
		`{"type":"Sequence","normalizers":123}`,
		`{"type":"Strip","strip_left":"bad","strip_right":false}`,
		`{"type":"Strip","strip_left":false,"strip_right":"bad"}`,
		`{"type":"Precompiled","precompiled_charsmap":123}`,
		`{"type":"Replace","pattern":123,"content":"x"}`,
		`{"type":"Replace","pattern":{"String":"a"},"content":123}`,
		`{"type":"Replace","pattern":{"String":123},"content":"x"}`,
		`{"type":"Replace","pattern":{"Regex":123},"content":"x"}`,
		`{"type":"Replace","pattern":{"String":""},"content":"x"}`,
	}
	for _, raw := range badSteps {
		if _, err := buildNormalizers(makeStep(t, raw)); err == nil {
			t.Errorf("buildNormalizers(%s) succeeded, want error", raw)
		}
	}

	// Precompiled and Replace wrap their underlying errors.
	if _, err := buildNormalizers(makeStep(t, `{"type":"Precompiled","precompiled_charsmap":"!!!"}`)); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("Precompiled error = %v, want wrapped error", err)
	}
	if _, err := buildNormalizers(makeStep(t, `{"type":"Replace","pattern":{"Regex":"["},"content":"x"}`)); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("Replace error = %v, want wrapped error", err)
	}

	// Strip with strip_left=true and strip_right=false trims only the left side.
	norms, err := buildNormalizers(makeStep(t, `{"type":"Strip","strip_left":true,"strip_right":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := norms[0]("  abc  "); got != "abc  " {
		t.Errorf("strip left = %q, want %q", got, "abc  ")
	}
}

func TestFindUnicodeClassAndEscapes(t *testing.T) {
	if got := findUnicodeClass(`a\`); got != "" {
		t.Errorf("trailing backslash = %q, want empty", got)
	}
	if got := findUnicodeClass(`\Q[[:space:]]`); got != "" {
		t.Errorf("unclosed \\Q = %q, want empty", got)
	}
	if got := findUnicodeClass(`\Q\E\s`); got != `\s` {
		t.Errorf("\\Q\\E\\s = %q, want \\s", got)
	}
	if got := findUnicodeClass(`[a][:space:]`); got != "" {
		t.Errorf("posix outside class = %q, want empty", got)
	}
	if got := findUnicodeClass(`[]a[:space:]]`); got != "[:space:]" {
		t.Errorf("leading ] in class = %q, want [:space:]", got)
	}
	if got := findUnicodeClass(`[^]a[:space:]]`); got != "[:space:]" {
		t.Errorf("leading ^] in class = %q, want [:space:]", got)
	}

	// Direct readEscape checks.
	if cls, next, ok := readEscape(`\Q\E`, 1); cls != "" || next != 3 || !ok {
		t.Errorf("readEscape(\\Q\\E) = (%q, %d, %v), want (\"\", 3, true)", cls, next, ok)
	}
	if cls, next, ok := readEscape(`\Qabc\E`, 1); cls != "" || next != 6 || !ok {
		t.Errorf("readEscape(\\Qabc\\E) = (%q, %d, %v), want (\"\", 6, true)", cls, next, ok)
	}
	if cls, next, ok := readEscape(`\Qabc`, 1); cls != "" || next != 0 || ok {
		t.Errorf("readEscape(\\Qabc) = (%q, %d, %v), want (\"\", 0, false)", cls, next, ok)
	}
	if cls, next, ok := readEscape(`a\sb`, 2); cls != `\s` || next != 2 || !ok {
		t.Errorf("readEscape(a\\sb) = (%q, %d, %v), want (\\s, 2, true)", cls, next, ok)
	}

	// Direct skipClassStart checks.
	skipCases := []struct {
		pattern string
		start   int
		want    int
	}{
		{"[", 1, 1},
		{"[^", 1, 2},
		{"[^]a]", 1, 3},
		{"[]a]", 1, 2},
		{"[a]", 1, 1},
	}
	for _, tc := range skipCases {
		if got := skipClassStart(tc.pattern, tc.start); got != tc.want {
			t.Errorf("skipClassStart(%q, %d) = %d, want %d", tc.pattern, tc.start, got, tc.want)
		}
	}
}

func TestCharsmapParsingLookupAndBoundaries(t *testing.T) {
	if unitValueMask != 0x7fffffff {
		t.Errorf("unitValueMask = %#x, want 0x7fffffff", unitValueMask)
	}
	if _, err := parseCharsmap("!!!not-base64!!!"); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("bad base64 err = %v, want wrapped error", err)
	}
	if _, err := parseCharsmap(base64.StdEncoding.EncodeToString([]byte{1, 2, 3})); err == nil {
		t.Error("3-byte charsmap succeeded, want error")
	}

	// 4-byte empty trie succeeds.
	empty, err := parseCharsmap(base64.StdEncoding.EncodeToString([]byte{0, 0, 0, 0}))
	if err != nil {
		t.Fatalf("empty charsmap: %v", err)
	}
	if got, ok := empty.lookup("a"); ok || got != "" {
		t.Errorf("empty lookup = (%q, %v), want (\"\", false)", got, ok)
	}

	// Exact size fit succeeds; 1 byte short fails with remaining byte count.
	exactRaw := binary.LittleEndian.AppendUint32(nil, 4)
	exactRaw = binary.LittleEndian.AppendUint32(exactRaw, 0)
	if _, err := parseCharsmap(base64.StdEncoding.EncodeToString(exactRaw)); err != nil {
		t.Fatalf("exact-fit charsmap: %v", err)
	}
	shortRaw := binary.LittleEndian.AppendUint32(nil, 4)
	shortRaw = append(shortRaw, 1, 2, 3)
	if _, err := parseCharsmap(base64.StdEncoding.EncodeToString(shortRaw)); err == nil {
		t.Error("short charsmap succeeded, want error")
	}

	// getUnitOffset with bit 9 clear and set.
	if got := getUnitOffset(5 << 10); got != 5 {
		t.Errorf("getUnitOffset(5<<10) = %d, want 5", got)
	}
	if got := getUnitOffset((5 << 10) | (1 << 9)); got != 5<<8 {
		t.Errorf("getUnitOffset(5<<10|1<<9) = %d, want %d", got, 5<<8)
	}

	// Leaf bit set in label slot must not match a byte label.
	rootOffset := uint32(1)
	pos := rootOffset ^ uint32('a')
	trie := make([]uint32, pos+1)
	trie[0] = rootOffset << 10
	trie[pos] = (1 << 31) | uint32('a') | unitHasLeaf
	cmLeafMask := &charsmap{trie: trie, strs: []byte("X\x00")}
	if got, ok := cmLeafMask.lookup("a"); ok || got != "" {
		t.Errorf("leaf-masked label matched (%q, %v)", got, ok)
	}

	// Wrong label must return false even when hasLeaf is set.
	trieWrong := make([]uint32, pos+1)
	trieWrong[0] = rootOffset << 10
	trieWrong[pos] = uint32('b') | unitHasLeaf
	cmWrong := &charsmap{trie: trieWrong, strs: []byte("X\x00")}
	if got, ok := cmWrong.lookup("a"); ok || got != "" {
		t.Errorf("wrong label matched (%q, %v)", got, ok)
	}

	// pos == len(trie) at first step returns false without panic.
	cmExactLen := &charsmap{trie: make([]uint32, pos), strs: []byte("X\x00")}
	cmExactLen.trie[0] = rootOffset << 10
	if got, ok := cmExactLen.lookup("a"); ok || got != "" {
		t.Errorf("pos==len(trie) matched (%q, %v)", got, ok)
	}

	// Leaf pos == len(trie) returns false without panic.
	leafPos := toUint32(len(trie))
	trieLeafOOB := make([]uint32, leafPos)
	trieLeafOOB[0] = rootOffset << 10
	trieLeafOOB[pos] = uint32('a') | unitHasLeaf | ((pos ^ leafPos) << 10)
	if got, ok := (&charsmap{trie: trieLeafOOB, strs: []byte("X\x00")}).lookup("a"); ok || got != "" {
		t.Errorf("leaf pos==len(trie) matched (%q, %v)", got, ok)
	}

	// start == len(strs) returns false without panic; missing NUL returns rest of strs; leading NUL returns empty string.
	validTrie := make([]uint32, pos+2)
	validTrie[0] = rootOffset << 10
	validTrie[pos] = uint32('a') | unitHasLeaf | ((pos ^ (pos + 1)) << 10)
	validTrie[pos+1] = (1 << 31) | 2
	if got, ok := (&charsmap{trie: validTrie, strs: []byte("XY")}).lookup("a"); ok || got != "" {
		t.Errorf("start==len(strs) matched (%q, %v)", got, ok)
	}
	validTrie[pos+1] = 1 << 31
	if got, ok := (&charsmap{trie: validTrie, strs: []byte("XY")}).lookup("a"); !ok || got != "XY" {
		t.Errorf("unterminated strs = (%q, %v), want (\"XY\", true)", got, ok)
	}
	if got, ok := (&charsmap{trie: validTrie, strs: []byte("\x00")}).lookup("a"); !ok || got != "" {
		t.Errorf("empty NUL string = (%q, %v), want (\"\", true)", got, ok)
	}

	// 6-byte grapheme cluster ("é" 2 bytes + two combining acutes 2+2 bytes = 6 bytes) is normalized rune-by-rune.
	trieSix := make([]uint32, 300)
	eBytes := []byte("é")
	b0 := uint32(eBytes[0])
	b1 := uint32(eBytes[1])
	// root base = 1 -> node1 at 1^b0; node1 base = 2 -> node2 at 2^b1; leaf at 3.
	n1 := uint32(1) ^ b0
	n2 := uint32(2) ^ b1
	trieSix[0] = 1 << 10
	trieSix[n1] = b0 | ((n1 ^ 2) << 10)
	trieSix[n2] = b1 | unitHasLeaf | ((n2 ^ 3) << 10)
	trieSix[3] = 1 << 31
	cmSix := &charsmap{trie: trieSix, strs: []byte("E\x00")}
	if got := cmSix.normalize("é\u0301"); got != "E" {
		t.Errorf("4-byte cluster = %q, want E", got)
	}
	if got := cmSix.normalize("é\u0301\u0301"); got != "E\u0301\u0301" {
		t.Errorf("6-byte cluster = %q, want E\\u0301\\u0301", got)
	}
}

func TestUnigramVocabularyAndLattice(t *testing.T) {
	intPtr := func(v int) *int { return &v }
	rawEntry := func(items ...string) []json.RawMessage {
		out := make([]json.RawMessage, len(items))
		for i, s := range items {
			out[i] = json.RawMessage(s)
		}
		return out
	}

	// unk_id bounds and malformed vocab entries.
	badModels := []unigramModel{
		{UnkID: intPtr(-1), Vocab: [][]json.RawMessage{rawEntry(`"<unk>"`, `0.0`)}},
		{UnkID: intPtr(1), Vocab: [][]json.RawMessage{rawEntry(`"<unk>"`, `0.0`)}},
		{UnkID: intPtr(0), Vocab: nil},
		{UnkID: intPtr(0), Vocab: [][]json.RawMessage{rawEntry(`"<unk>"`)}},
		{UnkID: intPtr(0), Vocab: [][]json.RawMessage{rawEntry(`123`, `0.0`)}},
	}
	for i, m := range badModels {
		if _, err := newVocabulary(m); err == nil {
			t.Errorf("bad model %d succeeded, want error", i)
		}
	}
	if _, err := newVocabulary(unigramModel{
		UnkID: intPtr(0),
		Vocab: [][]json.RawMessage{rawEntry(`"<unk>"`, `"bad"`)},
	}); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("bad score err = %v, want wrapped error", err)
	}

	// Valid vocabulary: verify unknownScore, empty piece, single-byte piece, maxPieceLen boundary, and hasSingle.
	v, err := newVocabulary(unigramModel{
		UnkID: intPtr(0),
		Vocab: [][]json.RawMessage{
			rawEntry(`"<unk>"`, `0.0`),
			rawEntry(`"a"`, `-2.0`),
			rawEntry(`"ab"`, `-1.0`),
			rawEntry(`"cd"`, `-1.0`),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if v.unknownScore != -12.0 {
		t.Errorf("unknownScore = %v, want -12.0", v.unknownScore)
	}
	if got := v.appendIDs([]int{9}, ""); !slices.Equal(got, []int{9}) {
		t.Errorf("empty piece = %v, want [9]", got)
	}
	if got := v.appendIDs(nil, "a"); !slices.Equal(got, []int{1}) {
		t.Errorf("single byte piece = %v, want [1]", got)
	}
	if got := v.appendIDs(nil, "abcd"); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("abcd = %v, want [2 3]", got)
	}
	if got := v.appendIDs(nil, "cx"); !slices.Equal(got, []int{0}) {
		t.Errorf("cx = %v, want [0]", got)
	}
}

func TestTemplateValidationAndSingleEntryPair(t *testing.T) {
	badTemplates := []string{
		`{"type":"TemplateProcessing","single":"bad","special_tokens":{}}`,
		`{"type":"TemplateProcessing","single":[],"special_tokens":{"<s>":{"ids":"bad"}}}`,
		`{"type":"TemplateProcessing","single":[{"Bad":{}}],"special_tokens":{}}`,
		`{"type":"TemplateProcessing","single":[],"special_tokens":{}}`,
		`{"type":"TemplateProcessing","single":[{"Sequence":{"id":"A","type_id":0}}],"pair":[{"Bad":{}}],"special_tokens":{}}`,
		`{"type":"TemplateProcessing","single":[{"SpecialToken":"bad"}],"special_tokens":{}}`,
		`{"type":"TemplateProcessing","single":[{"Sequence":"bad"}],"special_tokens":{}}`,
		`{"type":"TemplateProcessing","single":[{"SpecialToken":{"id":123}}],"special_tokens":{}}`,
		`{"type":"TemplateProcessing","single":[{"SpecialToken":{"id":"<s>","type_id":0}}],"special_tokens":{}}`,
		`{"type":"TemplateProcessing","single":[{"Sequence":{"id":123}}],"special_tokens":{}}`,
		`{"type":"TemplateProcessing","single":[{"Sequence":{"id":"C","type_id":0}}],"special_tokens":{}}`,
	}
	for _, raw := range badTemplates {
		if _, err := newTemplate(makeStep(t, raw)); err == nil {
			t.Errorf("newTemplate(%s) succeeded, want error", raw)
		}
	}

	tmpl, err := newTemplate(makeStep(t, `{"type":"TemplateProcessing","single":[{"Sequence":{"id":"A","type_id":0}}],"pair":[{"Sequence":{"id":"A","type_id":0}}],"special_tokens":{}}`))
	if err != nil {
		t.Fatal(err)
	}
	if !tmpl.hasPair() {
		t.Error("single-entry pair template reported hasPair=false")
	}
}

func TestPreTokenizerErrorsAndSplitBoundaries(t *testing.T) {
	if _, err := buildPreTokenizer(makeStep(t, `{"type":"Sequence","pretokenizers":123}`)); err == nil {
		t.Error("Sequence with non-array pretokenizers succeeded")
	}
	if _, err := buildPreTokenizer(makeStep(t, `{"type":"Metaspace","replacement":"ab","prepend_scheme":"always"}`)); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("Metaspace bad replacement err = %v, want wrapped error", err)
	}
	if _, err := buildPreTokenizer(makeStep(t, `{"type":"Metaspace","replacement":123,"prepend_scheme":"always"}`)); err == nil {
		t.Error("Metaspace non-string replacement succeeded")
	}
	if _, err := buildPreTokenizer(makeStep(t, `{"type":"Metaspace","replacement":"▁"}`)); err == nil {
		t.Error("Metaspace without prepend_scheme or add_prefix_space succeeded")
	}

	if got := splitMetaspace([]string{"prev"}, "", "▁"); !slices.Equal(got, []string{"prev"}) {
		t.Errorf("splitMetaspace empty = %v, want [prev]", got)
	}
	if got := splitMetaspace(nil, "▁▁", "▁"); !slices.Equal(got, []string{"▁", "▁"}) {
		t.Errorf("splitMetaspace adjacent = %v, want [▁ ▁]", got)
	}
}

func TestFileParsingTokenizerWrappingAndTruncation(t *testing.T) {
	var n int
	if err := (jsonObject{"k": json.RawMessage(`"str"`)}).read("k", &n); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("jsonObject.read err = %v, want wrapped error", err)
	}
	if _, err := parseTokenizerFile([]byte(`{`)); err == nil {
		t.Error("parseTokenizerFile accepted truncated JSON")
	}
	if _, err := parseTokenizerFile([]byte(`{"added_tokens":123}`)); err == nil {
		t.Error("parseTokenizerFile accepted bad added_tokens")
	}
	if _, err := parseTokenizerFile([]byte(`{"model":{"unk_id":"bad"}}`)); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("parseTokenizerFile bad model err = %v, want wrapped error", err)
	}
	var s step
	if err := json.Unmarshal([]byte(`123`), &s); err == nil {
		t.Error("step.UnmarshalJSON accepted number")
	}

	// Load and loadUnigramTokenizer error wrapping.
	dir := t.TempDir()
	badJSON := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSON, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(badJSON); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("Load bad json err = %v, want wrapped error", err)
	}
	badUnigram := filepath.Join(dir, "bad-unigram.json")
	if err := os.WriteFile(badUnigram, []byte(`{"model":{"type":"Unigram"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(badUnigram); err == nil || errors.Unwrap(err) == nil {
		t.Errorf("Load bad unigram err = %v, want wrapped error", err)
	}
	if _, err := loadUnigramTokenizer([]byte(`{`)); err == nil {
		t.Error("loadUnigramTokenizer accepted bad JSON")
	}
	wrapCases := []string{
		`{"model":{"type":"Unigram"}}`,
		`{"model":{"type":"Unigram","unk_id":0,"vocab":[["<unk>",0.0]]},"normalizer":{"type":"Nope"}}`,
		`{"model":{"type":"Unigram","unk_id":0,"vocab":[["<unk>",0.0]]},"pre_tokenizer":{"type":"Nope"}}`,
		`{"model":{"type":"Unigram","unk_id":0,"vocab":[["<unk>",0.0]]},"post_processor":{"type":"Nope"}}`,
	}
	for _, raw := range wrapCases {
		if _, err := loadUnigramTokenizer([]byte(raw)); err == nil || errors.Unwrap(err) == nil {
			t.Errorf("loadUnigramTokenizer(%s) err = %v, want wrapped error", raw, err)
		}
	}

	if id, found := findPadID(nil); id != 0 || found {
		t.Errorf("findPadID(nil) = (%d, %v), want (0, false)", id, found)
	}
	if a, b := truncateLongestFirst(5, 4, 5); a != 3 || b != 2 {
		t.Errorf("truncateLongestFirst(5, 4, 5) = (%d, %d), want (3, 2)", a, b)
	}
}
