package model

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func getTestProfiles() *Profiles {
	table := NewProfiles()
	table.Put(Profile{
		ID: DefaultModel, Aliases: []string{"e5-small"}, Title: "E5 small", Tier: "default", Dimensions: 384, MaxTokens: 512, Pooling: PoolMean,
		OnnxFile: "onnx/model_quantized.onnx", Dependencies: map[string]string{"onnx/model_quantized.onnx": "e5-graph", TokenizerFile: "e5-tokenizer"},
	})
	table.Put(Profile{
		ID: "Xenova/bge-m3", Aliases: []string{"bge-m3", "bge-m3-int8"}, Dimensions: 1024, MaxTokens: 8192, Pooling: PoolCLS,
		OnnxFile: "onnx/model_int8.onnx", Dependencies: map[string]string{"onnx/model_int8.onnx": "bge-graph", TokenizerFile: "bge-tokenizer"},
	})
	return table
}

func TestFindAcceptsAnAliasAndAnyCase(t *testing.T) {
	table := getTestProfiles()
	for _, name := range []string{"Xenova/bge-m3", "bge-m3", "BGE-M3", "bge-m3-int8"} {
		p, ok := table.Find(name)
		if !ok || p.ID != "Xenova/bge-m3" {
			t.Errorf("Find(%q) = %q, %v", name, p.ID, ok)
		}
	}
	if _, ok := table.Find("owner/unknown"); ok {
		t.Error("Find listed a model no profile names")
	}
}

func TestGetLocalAcceptsAnAliasAndAnyCase(t *testing.T) {
	table := getTestProfiles()
	for _, name := range []string{"Xenova/bge-m3", "bge-m3", "BGE-M3", "bge-m3-int8", " xenova/bge-m3 "} {
		p, err := table.GetLocal(name)
		if err != nil || p.ID != "Xenova/bge-m3" {
			t.Errorf("GetLocal(%q) = %q, %v", name, p.ID, err)
		}
	}
}

func TestGetLocalOfAnUnknownModelNamesWhereToAddAProfile(t *testing.T) {
	if _, err := getTestProfiles().GetLocal("owner/unknown"); err == nil || !strings.Contains(err.Error(), "plugin data directory") {
		t.Errorf("default user folder error = %v", err)
	}
	table := getTestProfiles().WithFolder("/data/profiles")
	for _, name := range []string{"owner/unknown", "openai/text-embedding-3-small", ""} {
		_, err := table.GetLocal(name)
		if !errors.Is(err, ErrNoProfile) {
			t.Fatalf("GetLocal(%q) error = %v, want ErrNoProfile", name, err)
		}
		if !strings.Contains(err.Error(), "/data/profiles") || !strings.Contains(err.Error(), ".json") {
			t.Errorf("error %q does not name the folder to add a profile to", err)
		}
		if !strings.HasSuffix(err.Error(), "choose one of "+DefaultModel+", Xenova/bge-m3") {
			t.Errorf("error %q does not list local IDs accurately", err)
		}
	}
}

func TestPutReplacesTheProfileOfTheSameIDAndKeepsItsPlace(t *testing.T) {
	table := getTestProfiles()

	table.Put(Profile{ID: DefaultModel, Dimensions: 768, MaxTokens: 512, Pooling: PoolMean, OnnxFile: "m.onnx"})

	p, err := table.GetLocal(DefaultModel)
	if err != nil || p.Dimensions != 768 {
		t.Errorf("GetLocal = %+v, %v, want the replacing profile", p, err)
	}
	if _, err := table.GetLocal("owner/unknown"); !strings.Contains(err.Error(), "choose one of "+DefaultModel+", Xenova/bge-m3") {
		t.Errorf("the order of the table changed: %v", err)
	}
}

func TestWithFolderCopiesTheTable(t *testing.T) {
	table := getTestProfiles()
	other := table.WithFolder("/data/profiles")

	other.Put(Profile{ID: "owner/added", Dimensions: 8, MaxTokens: 8, Pooling: PoolMean, OnnxFile: "m.onnx"})

	if _, ok := table.Find("owner/added"); ok {
		t.Error("a profile put into the copy is in the table")
	}
	if _, ok := other.Find("owner/added"); !ok {
		t.Error("the copy lost the profile put into it")
	}
}

func TestFindGivesACopyOfTheProfile(t *testing.T) {
	table := getTestProfiles()
	p, _ := table.Find("bge-m3")

	p.Aliases[0] = "changed"

	again, _ := table.Find("bge-m3")
	if again.Aliases[0] == "changed" {
		t.Errorf("a change of the returned profile changed the table: %+v", again)
	}
}

func TestDropStalePinsClearsThePinsOfAnotherFile(t *testing.T) {
	base := Profile{OnnxFile: "onnx/a.onnx", Revision: "r", SHA256: map[string]string{"onnx/a.onnx": "x"}, Dependencies: map[string]string{"onnx/a.onnx": "id"}}
	cases := map[string]struct {
		file  string
		named PinFlags
		check func(Profile) bool
	}{
		"the same file keeps every pin":             {"onnx/a.onnx", PinFlags{}, func(p Profile) bool { return p.Revision == "r" && p.SHA256 != nil && p.Dependencies != nil }},
		"a revision drops the shipped dependencies": {"onnx/a.onnx", PinFlags{Revision: true}, func(p Profile) bool { return p.Dependencies == nil && p.Revision == "r" }},
		"sums drop the shipped dependencies":        {"onnx/a.onnx", PinFlags{SHA256: true}, func(p Profile) bool { return p.Dependencies == nil && p.SHA256 != nil }},
		"another file drops all pins":               {"onnx/b.onnx", PinFlags{}, func(p Profile) bool { return p.Dependencies == nil && p.SHA256 == nil && p.Revision == "" }},
		"another file keeps what the owner names":   {"onnx/b.onnx", PinFlags{Dependencies: true, SHA256: true, Revision: true}, func(p Profile) bool { return p.Dependencies != nil && p.SHA256 != nil && p.Revision == "r" }},
	}
	for name, tc := range cases {
		p := base
		p.OnnxFile = tc.file

		DropStalePins(&p, base, tc.named)

		if !tc.check(p) {
			t.Errorf("%s: %+v", name, p)
		}
	}
}

func TestGetTokensCapsALocalModelAtTheChunkLimit(t *testing.T) {
	table := getTestProfiles()
	m3, err := table.GetLocal("Xenova/bge-m3")
	if err != nil {
		t.Fatal(err)
	}
	if m3.MaxTokens != 8192 || m3.GetTokens() != MaxChunkTokens {
		t.Errorf("bge-m3 tokens = %d of %d", m3.GetTokens(), m3.MaxTokens)
	}
}

func TestHandlingApplyAddsTheRolePrefixInFrontOfEveryText(t *testing.T) {
	h := InputFormat{QueryPrefix: "query: ", DocumentPrefix: "passage: "}
	texts := []string{"a", "b"}
	cases := []struct {
		role Role
		want []string
	}{
		{RoleDocument, []string{"passage: a", "passage: b"}},
		{RoleQuery, []string{"query: a", "query: b"}},
	}
	for _, tc := range cases {
		if got := h.Apply(tc.role, texts); !slices.Equal(got, tc.want) {
			t.Errorf("Apply(%v) = %q, want %q", tc.role, got, tc.want)
		}
	}
	if !slices.Equal(texts, []string{"a", "b"}) {
		t.Errorf("Apply changed its input: %q", texts)
	}
	if got := (InputFormat{}).Apply(RoleQuery, texts); !slices.Equal(got, texts) || &got[0] != &texts[0] {
		t.Errorf("no prefix changed or reallocated the texts: %q", got)
	}
}

func TestHandlingHashChangesWithWhatItCoversAndWithNothingElse(t *testing.T) {
	base := InputFormat{QueryPrefix: "query: ", DocumentPrefix: "passage: ", File: "model.onnx", Normalize: true, Tokenizer: "1"}
	want := base.Hash(512)
	if len(want) != 8 {
		t.Errorf("hash %q is not 8 characters", want)
	}
	same := base
	same.ExtraInputs = []string{InputPositionIDs}
	if got := same.Hash(512); got != want {
		t.Errorf("extra inputs changed the hash: %s", got)
	}
	changed := map[string]string{
		"query prefix":     func() string { h := base; h.QueryPrefix = "q: "; return h.Hash(512) }(),
		"document prefix":  func() string { h := base; h.DocumentPrefix = "d: "; return h.Hash(512) }(),
		"file":             func() string { h := base; h.File = "model_q4.onnx"; return h.Hash(512) }(),
		"normalize":        func() string { h := base; h.Normalize = false; return h.Hash(512) }(),
		"max tokens":       base.Hash(256),
		"tokenizer":        func() string { h := base; h.Tokenizer = "2"; return h.Hash(512) }(),
		"absent tokenizer": func() string { h := base; h.Tokenizer = ""; return h.Hash(512) }(),
	}
	for what, got := range changed {
		if got == want {
			t.Errorf("a change of the %s leaves the hash %s", what, want)
		}
	}
}

func TestHandlingIsZeroOnlyWhenItChangesNothing(t *testing.T) {
	if !(InputFormat{}).IsZero() {
		t.Error("an empty handling is not zero")
	}
	for _, h := range []InputFormat{{QueryPrefix: "q"}, {DocumentPrefix: "d"}, {File: "f"}, {Normalize: true}, {ExtraInputs: []string{InputPositionIDs}}, {Tokenizer: "1"}} {
		if h.IsZero() {
			t.Errorf("%+v is zero", h)
		}
	}
}

// The hash of a handling with no tokenizer was recorded before the tokenizer joined the handling: a
// connection and the mock model keep their recipe, so nothing they embedded is embedded again.
func TestAHandlingWithoutATokenizerHashesAsBefore(t *testing.T) {
	h := InputFormat{QueryPrefix: "query: ", DocumentPrefix: "passage: ", File: "model.onnx", Normalize: true}
	if got, want := h.Hash(512), "c69543d1"; got != want {
		t.Errorf("hash = %s, want %s as before the tokenizer joined the handling", got, want)
	}
}

func TestValidateRefusesWhatCannotRun(t *testing.T) {
	ok := Profile{ID: "a/b", Dimensions: 1, MaxTokens: 1, Pooling: PoolMean, OnnxFile: "m.onnx"}
	if err := ok.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Profile){
		"no id":          func(p *Profile) { p.ID = " " },
		"no dims":        func(p *Profile) { p.Dimensions = 0 },
		"no tokens":      func(p *Profile) { p.MaxTokens = 0 },
		"unknown pool":   func(p *Profile) { p.Pooling = "max" },
		"floor negative": func(p *Profile) { p.FloorHint = -0.1 },
		"floor too high": func(p *Profile) { p.FloorHint = 1 },
		"unknown input":  func(p *Profile) { p.ExtraInputs = []string{"past_key_values"} },
		"no file":        func(p *Profile) { p.OnnxFile = "" },
	} {
		p := ok
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestIsNormalizedFollowsTheFlag(t *testing.T) {
	isTrue, isFalse := true, false
	if !(Profile{Normalize: &isTrue}).IsNormalized() {
		t.Error("expected Normalize=true to be normalized")
	}
	if (Profile{Normalize: &isFalse}).IsNormalized() {
		t.Error("expected Normalize=false not to be normalized")
	}
}
