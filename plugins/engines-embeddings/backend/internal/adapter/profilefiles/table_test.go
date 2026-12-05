package profilefiles

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
)

func getShippedProfiles(t *testing.T) *model.Profiles {
	t.Helper()
	table, err := GetShippedProfiles()
	if err != nil {
		t.Fatalf("GetShippedProfiles: %v", err)
	}
	return table
}

func TestShippedProfilesAreValid(t *testing.T) {
	list, err := ReadProfiles(embeddedProfiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		if err := errors.Join(p.Validate(), model.CheckTokenizerNamed(p)); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
	}
}

func TestShippedProfilesPinTheFilesOfEveryLocalModel(t *testing.T) {
	table := getShippedProfiles(t)
	curated := table.GetCurated()
	if len(curated) < 2 {
		t.Fatalf("GetCurated() returned %d profiles, want at least 2", len(curated))
	}
	for _, p := range curated {
		if p.Tier == "" {
			t.Errorf("%s: unexpected curated profile Tier=%q", p.ID, p.Tier)
		}
		if p.Revision != "" || p.SHA256 != nil {
			t.Errorf("%s: a shipped profile pins its files by address: %q %v", p.ID, p.Revision, p.SHA256)
		}
		for _, name := range []string{p.OnnxFile, model.TokenizerFile} {
			if p.Dependencies[name] == "" {
				t.Errorf("%s: no dependency for %s", p.ID, name)
			}
		}
	}
}

func TestShippedDefaultKeepsItsPrefixes(t *testing.T) {
	p, err := getShippedProfiles(t).GetLocal(model.DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if p.QueryPrefix != "query: " || p.DocumentPrefix != "passage: " {
		t.Errorf("prefixes = %q, %q; a multilingual-e5 model needs query: and passage:", p.QueryPrefix, p.DocumentPrefix)
	}
	if p.Dimensions != 384 || p.Pooling != model.PoolMean || p.GetModelFile() != "model_quantized.onnx" {
		t.Errorf("profile = %+v", p)
	}
}

func TestGetLocalAcceptsAnAliasAndAnyCase(t *testing.T) {
	table := getShippedProfiles(t)
	for _, name := range []string{"Xenova/bge-m3", "bge-m3", "BGE-M3", "bge-m3-int8", " xenova/bge-m3 "} {
		p, err := table.GetLocal(name)
		if err != nil || p.ID != "Xenova/bge-m3" {
			t.Errorf("GetLocal(%q) = %q, %v", name, p.ID, err)
		}
	}
}

func TestGetLocalOfAnUnknownModelNamesWhereToAddAProfile(t *testing.T) {
	if _, err := getShippedProfiles(t).GetLocal("owner/unknown"); err == nil || !strings.Contains(err.Error(), "plugin data directory") {
		t.Errorf("default user folder error = %v", err)
	}
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles", nil, func(string, error) {})
	for _, name := range []string{"owner/unknown", "openai/text-embedding-3-small", ""} {
		_, err := table.GetLocal(name)
		if !errors.Is(err, model.ErrNoProfile) {
			t.Fatalf("GetLocal(%q) error = %v, want model.ErrNoProfile", name, err)
		}
		if !strings.Contains(err.Error(), "/data/profiles") || !strings.Contains(err.Error(), ".json") {
			t.Errorf("error %q does not name the folder to add a profile to", err)
		}
		if !strings.HasSuffix(err.Error(), "choose one of "+model.DefaultModel+", onnx-community/harrier-oss-v1-270m-ONNX, Xenova/bge-m3") {
			t.Errorf("error %q does not list local IDs accurately", err)
		}
	}
}

func TestTheShippedTableListsLocalModelsOnly(t *testing.T) {
	table := getShippedProfiles(t)
	for _, id := range []string{"text-embedding-3-large", "openai/text-embedding-3-small", "baai/bge-m3", "*"} {
		if _, err := table.GetLocal(id); !errors.Is(err, model.ErrNoProfile) {
			t.Errorf("GetLocal(%q) = %v, want model.ErrNoProfile", id, err)
		}
	}
}

func TestAProfileFileCannotMarkAModelAsRemote(t *testing.T) {
	var reported []string
	files := []File{{Path: "service.json", Data: []byte(`{"id":"owner/service","title":"Service","remote":true,"dims":256,"maxTokens":2048,"pooling":"cls"}`)}}
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles", files, func(file string, _ error) { reported = append(reported, file) })

	if _, err := table.GetLocal("owner/service"); err == nil || len(reported) != 1 {
		t.Errorf("GetLocal = %v, reported %v, want the file skipped", err, reported)
	}
}

func TestUserProfileAddsAModel(t *testing.T) {
	var reported []string
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles",
		[]File{{Path: "mine.json", Data: []byte(
			`{"id":"owner/my-model","title":"Mine","dims":256,"maxTokens":2048,` +
				`"pooling":"last","queryPrefix":"q: ","onnxFile":"onnx/model.onnx","tokenizer":"bpe","extraInputs":["position_ids"]}`,
		)}},
		func(file string, _ error) { reported = append(reported, file) },
	)

	p, err := table.GetLocal("owner/my-model")
	if err != nil || len(reported) != 0 {
		t.Fatalf("GetLocal = %v, reported %v", err, reported)
	}
	if p.Dimensions != 256 || p.Pooling != model.PoolLast || p.GetTokens() != model.MaxChunkTokens || !p.IsNormalized() {
		t.Errorf("profile = %+v", p)
	}
	if !slices.Contains(p.ExtraInputs, model.InputPositionIDs) {
		t.Errorf("extraInputs = %v", p.ExtraInputs)
	}
}

func TestUserProfileOverridesTheFieldsItNamesAndKeepsTheRest(t *testing.T) {
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles",
		[]File{{Path: "e5.json", Data: []byte(`[{"id":"Xenova/multilingual-e5-small","queryPrefix":"search_query: ","documentPrefix":"search_document: "}]`)}},
		func(file string, err error) { t.Errorf("reported %s: %v", file, err) },
	)

	p, err := table.GetLocal(model.DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if p.QueryPrefix != "search_query: " || p.DocumentPrefix != "search_document: " {
		t.Errorf("prefixes = %q, %q", p.QueryPrefix, p.DocumentPrefix)
	}
	if p.Dimensions != 384 || len(p.Dependencies) == 0 {
		t.Errorf("an unnamed field was lost: %+v", p)
	}
	shipped, err := getShippedProfiles(t).GetLocal(model.DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if shipped.QueryPrefix != "query: " {
		t.Error("the override changed the shipped table")
	}
}

func TestUserProfileKeysAreMatchedWithoutRegardToCase(t *testing.T) {
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles",
		[]File{{Path: "e5.json", Data: []byte(`{"ID":"Xenova/multilingual-e5-small","QueryPrefix":"search_query: ","OnnxFile":"onnx/model_int8.onnx"}`)}},
		func(file string, err error) { t.Errorf("reported %s: %v", file, err) },
	)

	p, err := table.GetLocal(model.DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if p.QueryPrefix != "search_query: " || p.OnnxFile != "onnx/model_int8.onnx" || p.Dependencies != nil {
		t.Errorf("keys in another case were not read: %+v", p)
	}
}

func TestUserProfileThatChangesTheFileDropsThePins(t *testing.T) {
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles",
		[]File{{Path: "e5.json", Data: []byte(`{"id":"Xenova/multilingual-e5-small","onnxFile":"onnx/model_int8.onnx"}`)}},
		func(file string, err error) { t.Errorf("reported %s: %v", file, err) },
	)

	p, err := table.GetLocal(model.DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if p.OnnxFile != "onnx/model_int8.onnx" || p.Revision != "" || p.SHA256 != nil || p.Dependencies != nil {
		t.Errorf("pins of the old file kept: %+v", p)
	}

	tablePinned := WithUserProfiles(getShippedProfiles(t), "/data/profiles",
		[]File{{Path: "e5.json", Data: []byte(`{"id":"Xenova/multilingual-e5-small","onnxFile":"onnx/model_int8.onnx","sha256":{"onnx/model_int8.onnx":"abc"}}`)}},
		func(file string, err error) { t.Errorf("reported %s: %v", file, err) },
	)
	p2, err := tablePinned.GetLocal(model.DefaultModel)
	if err != nil || p2.SHA256["onnx/model_int8.onnx"] != "abc" || p2.Dependencies != nil {
		t.Errorf("explicit sha256 pin lost: %+v, %v", p2, err)
	}
}

func TestUserProfileByAnAliasOverridesTheModelOfTheAlias(t *testing.T) {
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles", []File{{Path: "m3.json", Data: []byte(`{"id":"bge-m3","floorHint":0.5}`)}}, func(string, error) {})

	p, err := table.GetLocal("Xenova/bge-m3")
	if err != nil || p.FloorHint != 0.5 {
		t.Errorf("GetLocal = %+v, %v", p, err)
	}
	if n := len(table.GetCurated()); n != len(getShippedProfiles(t).GetCurated()) {
		t.Errorf("an alias added a model: %d curated", n)
	}
}

func TestMalformedUserFilesAreReportedAndSkipped(t *testing.T) {
	files := []File{}
	files = append(files, File{Path: "a-broken.json", Data: []byte(`{"id": "owner/x", `)})
	files = append(files, File{Path: "b-nodims.json", Data: []byte(`{"id":"owner/y","maxTokens":512,"pooling":"mean","onnxFile":"onnx/m.onnx","tokenizer":"bpe"}`)})
	files = append(
		files,
		File{Path: "c-unknown-field.json", Data: []byte(`{"id":"owner/z","dims":8,"maxTokens":8,"pooling":"mean","onnxFile":"m.onnx","tokenizer":"bpe","querryPrefix":"x"}`)},
	)
	files = append(
		files,
		File{
			Path: "d-half.json",
			Data: []byte(
				`[{"id":"owner/ok","dims":8,"maxTokens":8,"pooling":"mean","onnxFile":"m.onnx","tokenizer":"bpe"},{"id":"owner/bad","dims":8,"maxTokens":8,"pooling":"median","onnxFile":"m.onnx","tokenizer":"bpe"}]`,
			),
		},
	)
	files = append(files, File{Path: "e-good.json", Data: []byte(`{"id":"owner/good","dims":8,"maxTokens":8,"pooling":"mean","onnxFile":"m.onnx","tokenizer":"bpe"}`)})
	files = append(files, File{Path: "f-array.json", Data: []byte(`[broken`)})
	reported := map[string]error{}
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles", files, func(file string, err error) { reported[file] = err })

	for _, name := range []string{"a-broken.json", "b-nodims.json", "c-unknown-field.json", "d-half.json", "f-array.json"} {
		if reported[name] == nil {
			t.Errorf("%s was not reported", name)
		}
	}
	if len(reported) != 5 {
		t.Errorf("reported %v, want the five broken files", reported)
	}
	for _, id := range []string{"owner/x", "owner/y", "owner/z", "owner/ok", "owner/bad"} {
		if _, err := table.GetLocal(id); err == nil {
			t.Errorf("%s from a skipped file is listed", id)
		}
	}
	if _, err := table.GetLocal("owner/good"); err != nil {
		t.Errorf("a good file next to broken ones was skipped: %v", err)
	}
	if _, err := table.GetLocal(model.DefaultModel); err != nil {
		t.Errorf("the shipped table lost a model: %v", err)
	}
}

func TestGetTokensCapsALocalModelAtTheChunkLimit(t *testing.T) {
	table := getShippedProfiles(t)
	m3, err := table.GetLocal("Xenova/bge-m3")
	if err != nil {
		t.Fatal(err)
	}
	if m3.MaxTokens != 8192 || m3.GetTokens() != model.MaxChunkTokens {
		t.Errorf("bge-m3 tokens = %d of %d", m3.GetTokens(), m3.MaxTokens)
	}
}

func TestEveryCuratedModelWithAQueryPrefixAppliesItToQueries(t *testing.T) {
	for _, p := range getShippedProfiles(t).GetCurated() {
		h := p.GetHandling()
		got := h.Apply(model.RoleQuery, []string{"x"})[0]
		if got != p.QueryPrefix+"x" {
			t.Errorf("%s: a query reads %q without its prefix %q", p.ID, got, p.QueryPrefix)
		}
		if doc := h.Apply(model.RoleDocument, []string{"x"})[0]; doc != p.DocumentPrefix+"x" {
			t.Errorf("%s: a document reads %q", p.ID, doc)
		}
	}
}

func TestOptionTextsNameTierSizeAndWidth(t *testing.T) {
	p, err := getShippedProfiles(t).GetLocal(model.DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.GetOptionTitle(); got != "E5 small (default, CPU, 118 MB)" {
		t.Errorf("title = %q", got)
	}
	if got := p.GetOptionDetail(); got != "384 dims · Hugging Face" {
		t.Errorf("detail = %q", got)
	}
}

func TestReadProfilesErrorsAndTheTableCopies(t *testing.T) {
	if _, err := ReadProfiles([]byte("[broken")); err == nil {
		t.Error("expected ReadProfiles to fail on broken array")
	}
	if _, err := ReadProfiles([]byte(`[{"unknown":1}]`)); err == nil {
		t.Error("expected ReadProfiles to fail on unknown field")
	}

	origEmbedded := embeddedProfiles
	defer func() { embeddedProfiles = origEmbedded }()
	embeddedProfiles = []byte("[broken")
	if table, err := GetShippedProfiles(); table == nil || err == nil || errors.Unwrap(err) == nil {
		t.Errorf("GetShippedProfiles on broken JSON = (%v, %v), want non-nil table and wrapped error", table, err)
	}
	embeddedProfiles = []byte(`[{"id":"x","dims":0}]`)
	if table, err := GetShippedProfiles(); table == nil || err == nil || errors.Unwrap(err) == nil {
		t.Errorf("GetShippedProfiles on invalid profile = (%v, %v), want non-nil table and wrapped error", table, err)
	}
	embeddedProfiles = origEmbedded

	table := getShippedProfiles(t)
	withExtra := WithUserProfiles(table, "/data/profiles",
		[]File{{Path: "extra.json", Data: []byte(`{"id":"Xenova/bge-m3","extraInputs":["position_ids"]}`)}},
		func(string, error) {},
	)
	m3, err := withExtra.GetLocal("Xenova/bge-m3")
	if err != nil {
		t.Fatal(err)
	}
	m3.Aliases[0] = "changed"
	m3.ExtraInputs[0] = "changed"
	m3.Dependencies[model.TokenizerFile] = "changed"

	m3Again, err := withExtra.GetLocal("Xenova/bge-m3")
	if err != nil {
		t.Fatal(err)
	}
	if m3Again.Aliases[0] == "changed" || m3Again.ExtraInputs[0] == "changed" || m3Again.Dependencies[model.TokenizerFile] == "changed" {
		t.Errorf("mutating returned Profile mutated table state: %+v", m3Again)
	}
}

func TestShippedProfilesNameTheKindOfTheirTokenizer(t *testing.T) {
	table := getShippedProfiles(t)
	want := map[string]string{
		"Xenova/multilingual-e5-small":            "unigram",
		"Xenova/bge-m3":                           "unigram",
		"onnx-community/harrier-oss-v1-270m-ONNX": "bpe",
	}
	for id, kind := range want {
		p, err := table.GetLocal(id)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Tokenizer; got != kind {
			t.Errorf("%s: tokenizer %q, want %q", id, got, kind)
		}
	}
}

func TestAUserProfileThatAddsAModelWithoutATokenizerIsReportedAndSkipped(t *testing.T) {
	var reported error
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles",
		[]File{{Path: "mine.json", Data: []byte(`{"id":"owner/mine","dims":8,"maxTokens":8,"pooling":"mean","onnxFile":"m.onnx"}`)}},
		func(_ string, err error) { reported = err },
	)
	if reported == nil || !strings.Contains(reported.Error(), "tokenizer") {
		t.Errorf("reported %v, want an error that names the tokenizer", reported)
	}
	if _, err := table.GetLocal("owner/mine"); err == nil {
		t.Error("a model without a tokenizer is in the table")
	}
}

func TestAUserProfileWithAnUnknownTokenizerIsReportedAndSkipped(t *testing.T) {
	var reported error
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles",
		[]File{{Path: "mine.json", Data: []byte(`{"id":"owner/mine","dims":8,"maxTokens":8,"pooling":"mean","onnxFile":"m.onnx","tokenizer":"wordpiece"}`)}},
		func(_ string, err error) { reported = err },
	)
	if reported == nil || !strings.Contains(reported.Error(), "wordpiece") {
		t.Errorf("reported %v, want an error that names the tokenizer wordpiece", reported)
	}
	if _, err := table.GetLocal("owner/mine"); err == nil {
		t.Error("a model with an unknown tokenizer is in the table")
	}
}

func TestAUserProfileMergedOverAShippedOneKeepsItsTokenizer(t *testing.T) {
	var reported []string
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles",
		[]File{
			{Path: "e5.json", Data: []byte(`{"id":"Xenova/multilingual-e5-small","documentPrefix":"doc: "}`)},
			{Path: "harrier.json", Data: []byte(`{"id":"onnx-community/harrier-oss-v1-270m-ONNX","queryPrefix":"Q: "}`)},
		},
		func(file string, _ error) { reported = append(reported, file) },
	)
	if len(reported) != 0 {
		t.Fatalf("reported %v", reported)
	}
	for id, kind := range map[string]string{model.DefaultModel: "unigram", "onnx-community/harrier-oss-v1-270m-ONNX": "bpe"} {
		p, err := table.GetLocal(id)
		if err != nil {
			t.Fatal(err)
		}
		if got := p.Tokenizer; got != kind {
			t.Errorf("%s: tokenizer %q after a merge, want %q", id, got, kind)
		}
	}
}

const pinnedRevision = "0123456789abcdef0123456789abcdef01234567"

func getMergedDefault(t *testing.T, entry string) model.Profile {
	t.Helper()
	table := WithUserProfiles(getShippedProfiles(t), "/data/profiles",
		[]File{{Path: "e5.json", Data: []byte(entry)}},
		func(file string, err error) { t.Errorf("reported %s: %v", file, err) },
	)
	p, err := table.GetLocal(model.DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestUserProfileThatPinsARevisionDropsTheShippedDependencies(t *testing.T) {
	p := getMergedDefault(t, `{"id":"Xenova/multilingual-e5-small","revision":"`+pinnedRevision+`"}`)

	if p.Dependencies != nil {
		t.Errorf("dependencies = %v, want none: the shipped files would be fetched instead of the pinned revision", p.Dependencies)
	}
	if p.Revision != pinnedRevision || p.OnnxFile != "onnx/model_quantized.onnx" {
		t.Errorf("revision %q, onnxFile %q; want the pin and the shipped file", p.Revision, p.OnnxFile)
	}
}

func TestUserProfileThatPinsSumsDropsTheShippedDependencies(t *testing.T) {
	p := getMergedDefault(t, `{"id":"Xenova/multilingual-e5-small","sha256":{"onnx/model_quantized.onnx":"abc"}}`)

	if p.Dependencies != nil {
		t.Errorf("dependencies = %v, want none: the shipped files would be fetched instead of the pinned sums", p.Dependencies)
	}
	if p.SHA256["onnx/model_quantized.onnx"] != "abc" {
		t.Errorf("sha256 = %v, want the abc of the file", p.SHA256)
	}
}

func TestUserProfileThatPinsARevisionKeepsTheDependenciesItNames(t *testing.T) {
	p := getMergedDefault(t, `{"id":"Xenova/multilingual-e5-small","revision":"`+pinnedRevision+`","dependencies":{"onnx/model_quantized.onnx":"mine-graph","tokenizer.json":"mine-tok"}}`)

	want := map[string]string{"onnx/model_quantized.onnx": "mine-graph", "tokenizer.json": "mine-tok"}
	if !maps.Equal(p.Dependencies, want) {
		t.Errorf("dependencies = %v, want the %v of the file", p.Dependencies, want)
	}
	if p.Revision != pinnedRevision {
		t.Errorf("revision = %q, want %q", p.Revision, pinnedRevision)
	}
}

func TestProfileNamingTheOldPoolingIsRejected(t *testing.T) {
	var reported error
	table := WithUserProfiles(
		getShippedProfiles(t),
		"/data/profiles",
		[]File{{Path: "h.json", Data: []byte(`{"id":"owner/h","dims":8,"maxTokens":8,"pooling":"head","onnxFile":"m.onnx","tokenizer":"bpe"}`)}},
		func(_ string, err error) { reported = err },
	)
	if reported == nil {
		t.Error("a profile with the pooling head was not reported")
	}
	if _, err := table.GetLocal("owner/h"); err == nil {
		t.Error("a profile with the pooling head is in the table")
	}
}

func TestShippedProfileNamingTheOldPoolingIsRejected(t *testing.T) {
	origEmbedded := embeddedProfiles
	t.Cleanup(func() { embeddedProfiles = origEmbedded })
	embeddedProfiles = []byte(`[{"id":"x","dims":8,"maxTokens":8,"pooling":"head","onnxFile":"m.onnx"}]`)
	if _, err := GetShippedProfiles(); err == nil {
		t.Error("GetShippedProfiles accepted the pooling head")
	}
}
