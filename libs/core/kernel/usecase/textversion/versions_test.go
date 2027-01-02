package textversion_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion/textversiontest"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/textstore"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/textfile"
)

const (
	pdfReader   = "org.numen.readers-pdf"
	ocr         = "org.numen.engines-ocr"
	proofreader = "org.numen.tools-proofreading"
	player      = "org.numen.views-media-viewer"
	scanPath    = "books/scan.pdf"

	kindPage        domain.TextKind = "page-text"
	kindRecognition domain.TextKind = "recognition"
)

// scene is one vault holding one PDF, and the three plugins of the worked example:
// a reader of the PDF's own text layer that runs on its own and declares no menu
// entry, a recognizer, and a proofreader of both kinds of text.
type scene struct {
	vault    domain.Vault
	versions *textversiontest.TextVersions
	plugins  *plugins
	listener *listener
	reader   *fakeProvider
	ocr      *fakeProvider
	fixer    *fakeProvider
	files    map[string][]byte
	reads    int
	stores   *textstore.Stores
	byID     map[string]*fakeProvider
}

func newScene(t *testing.T) *scene {
	t.Helper()
	stores := textstore.Open(t, "v1")
	s := &scene{
		vault:    stores.Vault,
		stores:   stores,
		listener: &listener{},
		files:    map[string][]byte{scanPath: []byte("%PDF scan, first printing")},
		plugins:  &plugins{all: []string{ocr, pdfReader, proofreader}},
	}
	page := func(word string, n int) domain.TextSegment {
		return domain.TextSegment{Text: word + " ", Selector: domain.Selector(`{"page":` + strconv.Itoa(n+1) + `}`)}
	}
	s.reader = &fakeProvider{pluginID: pdfReader, kind: kindPage, files: s.files,
		make: func(string, domain.VersionText, bool) []domain.TextSegment {
			return []domain.TextSegment{page("layer", 0), page("thw", 1)}
		}}
	s.ocr = &fakeProvider{pluginID: ocr, kind: kindRecognition, files: s.files,
		make: func(string, domain.VersionText, bool) []domain.TextSegment {
			return []domain.TextSegment{page("scanned", 0), page("thw", 1)}
		}}
	s.fixer = &fakeProvider{pluginID: proofreader, kind: kindRecognition, files: s.files,
		make: func(_ string, source domain.VersionText, _ bool) []domain.TextSegment {
			return []domain.TextSegment{{Text: strings.ReplaceAll(source.Text, "thw", "the")}}
		}}
	s.byID = map[string]*fakeProvider{pdfReader: s.reader, ocr: s.ocr, proofreader: s.fixer}
	readers := readCounter{fileReaders: s.files, reads: &s.reads}
	versions := textversiontest.NewTextVersions(stores.Versions, stores.Files, s.plugins, readers, steppingClock())
	s.versions = versions
	versions.Changes.SetListener(s.listener)
	for _, p := range []*fakeProvider{s.reader, s.ocr, s.fixer} {
		p.versions, p.vault = versions, s.vault
	}
	return s
}

func (s *scene) recordScan(t *testing.T) {
	t.Helper()
	s.stores.SaveSource(t, domain.Source{FileStat: domain.FileStat{
		Path: scanPath, Size: int64(len(s.files[scanPath])), ModTime: getFilesTime(),
	}})
}

func (s *scene) getTextPath(name string) string {
	return filepath.Join(s.vault.Path, ".numen", textdomain.FilesFolder, name)
}

func (s *scene) hasFile(t *testing.T, name string) bool {
	t.Helper()
	return slices.Contains(s.stores.ListFiles(t), name)
}

func (s *scene) getContentHash() string { return domain.HashContent(s.files[scanPath]) }

func (s *scene) getLiveVersion(t *testing.T) (domain.TextVersionID, string) {
	t.Helper()
	listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, s.getContentHash())
	if err != nil {
		t.Fatal(err)
	}
	if listing.Live == "" {
		return "", ""
	}
	text, err := s.versions.Texts.GetLiveText(t.Context(), s.vault, scanPath, s.getContentHash())
	if err != nil {
		t.Fatalf("read the live text: %v", err)
	}
	return listing.Live, text.Text
}

func (s *scene) requireLive(t *testing.T, step string, wantID domain.TextVersionID, wantText string) {
	t.Helper()
	id, text := s.getLiveVersion(t)
	if id != wantID || text != wantText {
		t.Fatalf("%s: the live version is %q with %q, want %q with %q", step, id, text, wantID, wantText)
	}
}

func (s *scene) runEntry(t *testing.T, pluginID string) {
	t.Helper()
	var source domain.TextVersionID
	if pluginID == proofreader {
		source, _ = s.getLiveVersion(t)
	}
	if err := s.byID[pluginID].create(t.Context(), scanPath, source); err != nil {
		t.Fatalf("the plugin %s: %v", pluginID, err)
	}
}

func (s *scene) requestText(t *testing.T) {
	t.Helper()
	s.runEntry(t, pdfReader)
}

func (s *scene) getReaderVersion() domain.TextVersionID {
	return domain.NewTextVersionID(pdfReader, "file-"+s.getContentHash()[:8])
}

func getProofreadingOf(source domain.TextVersionID) domain.TextVersionID {
	return domain.NewTextVersionID(proofreader, "from-"+strings.ReplaceAll(string(source), "/", "-"))
}

func TestThePDFExampleShowsTheLiveVersionAtEveryStep(t *testing.T) {
	s := newScene(t)
	a := s.getReaderVersion()
	b := getProofreadingOf(a)
	c := domain.NewTextVersionID(ocr, "file-"+s.getContentHash()[:8])
	d := getProofreadingOf(c)

	// A: the file has no version, so the standalone reader is queried for one.
	s.requestText(t)
	s.requireLive(t, "A from the file", a, "layer thw ")
	if got := s.listener.take(); !slices.Equal(got, []string{scanPath}) {
		t.Fatalf("putting A reported %v, want one change of %s", got, scanPath)
	}

	// B: proofread A.
	s.runEntry(t, proofreader)
	s.requireLive(t, "B from A", b, "layer the ")

	// C: recognize the file.
	s.runEntry(t, ocr)
	s.requireLive(t, "C from the file", c, "scanned thw ")

	// D: proofread C, which is what the file shows now.
	s.runEntry(t, proofreader)
	s.requireLive(t, "D from C", d, "scanned the ")
}

func TestADisabledPluginsVersionStaysLiveAndReadable(t *testing.T) {
	s := newScene(t)
	s.runEntry(t, ocr)
	c := domain.NewTextVersionID(ocr, "file-"+s.getContentHash()[:8])
	s.plugins.setEnabled(ocr, false)

	s.requireLive(t, "OCR disabled", c, "scanned thw ")
	text, err := s.versions.Texts.GetVersionText(t.Context(), s.vault, scanPath, c)
	if err != nil || text.Text != "scanned thw " {
		t.Fatalf("the version of a disabled plugin reads %q (%v)", text.Text, err)
	}
}

func TestAVersionWhoseFileChangedIsNotLive(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	s.runEntry(t, proofreader)
	b := getProofreadingOf(s.getReaderVersion())
	proofread, _ := s.findVersion(t, b)
	if err := os.WriteFile(s.getTextPath(proofread.File), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}

	s.requireLive(t, "after B's file changed", s.getReaderVersion(), "layer thw ")
	if _, err := s.versions.Texts.GetVersionText(t.Context(), s.vault, scanPath, b); !errors.Is(err, textdomain.ErrNoText) {
		t.Fatalf("reading a changed version file: got %v, want ErrNoText", err)
	}
}

func TestCreateEditMakesANewLiveVersionOfTheEditingPlugin(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	a := s.getReaderVersion()
	s.listener.take()

	edit, err := s.versions.CreateEdit(t.Context(), s.vault, textdomain.Edit{
		PluginID: player, Path: scanPath, Source: a,
		Segments: []domain.TextSegment{{Text: "layer the ", Selector: `{"page":1}`}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if edit.PluginID != player || edit.Source != a || edit.Kind != kindPage || !s.hasFile(t, edit.File) {
		t.Fatalf("the edit is %+v, want a %s version of %s made by the player", edit, kindPage, a)
	}
	s.requireLive(t, "after the edit", edit.GetID(), "layer the ")
	if got := s.listener.take(); !slices.Equal(got, []string{scanPath}) {
		t.Fatalf("the edit reported %v, want one change of %s", got, scanPath)
	}

	again, err := s.versions.CreateEdit(t.Context(), s.vault, textdomain.Edit{
		PluginID: player, Path: scanPath, Source: edit.GetID(), Segments: []domain.TextSegment{{Text: "the layer"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if again.GetID() == edit.GetID() || again.Source != edit.GetID() {
		t.Fatalf("a second edit is %+v, want a new version made from %s", again, edit.GetID())
	}
	s.requireLive(t, "after the second edit", again.GetID(), "the layer")
}

func TestCreateEditRejectsASourceTheFileDoesNotHave(t *testing.T) {
	s := newScene(t)
	_, err := s.versions.CreateEdit(t.Context(), s.vault, textdomain.Edit{PluginID: player, Path: scanPath, Source: "x/y"})
	if !errors.Is(err, textdomain.ErrNoText) {
		t.Fatalf("got %v, want ErrNoText", err)
	}
}

func TestReplacingTheFileMakesItsVersionsStale(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	s.runEntry(t, proofreader)
	first := s.getContentHash()

	s.files[scanPath] = []byte("%PDF scan, second printing")
	if id, _ := s.getLiveVersion(t); id != "" {
		t.Fatalf("%s is live after the file was replaced", id)
	}
	if _, err := s.versions.Texts.GetLiveText(t.Context(), s.vault, scanPath, s.getContentHash()); !errors.Is(err, textdomain.ErrNoText) {
		t.Fatalf("the live text of a replaced file: got %v, want ErrNoText", err)
	}

	s.requestText(t)
	if got := s.reader.getCreatedCount(); got != 2 {
		t.Fatalf("the reader made %d texts, want 2", got)
	}
	s.requireLive(t, "after the replacement", s.getReaderVersion(), "layer thw ")

	listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, first)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(listing.Live), proofreader+"/") {
		t.Fatalf("for the first bytes the live version is %q, want the proofreading", listing.Live)
	}
}

func TestDeletePluginVersionsRemovesTheRecordsAndReportsTheFiles(t *testing.T) {
	s := newScene(t)
	s.recordScan(t)
	s.runEntry(t, ocr)
	s.listener.take()

	if err := s.versions.DeletePluginVersions(t.Context(), s.vault, ocr); err != nil {
		t.Fatal(err)
	}
	listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, scanPath, s.getContentHash())
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Versions) != 0 || listing.Live != "" {
		t.Fatalf("after the plugin's data was deleted the scan has %+v", listing)
	}
	if got := s.listener.take(); !slices.Equal(got, []string{scanPath}) {
		t.Fatalf("deleting the plugin's versions reported %v, want one change of %s", got, scanPath)
	}
}

func TestReplacingAVersionKeepsItsCreationTimeAndOnlyItsRequestedSegments(t *testing.T) {
	s := newScene(t)
	s.recordScan(t)
	s.put(t, plugin.TextPut{Segments: []domain.TextSegment{{Text: "one "}, {Text: "two "}}})
	before := s.stores.ListRecords(t, "")[0]
	s.put(t, plugin.TextPut{KeptSegmentCount: 1, Segments: []domain.TextSegment{{Text: "three"}}})
	after := s.stores.ListRecords(t, "")
	if len(after) != 1 || !after[0].Version.CreateTime.Equal(before.Version.CreateTime) || !after[0].WriteTime.After(before.WriteTime) {
		t.Fatalf("before = %+v, after = %+v", before, after)
	}
	if _, words := s.getLiveVersion(t); words != "one three" {
		t.Errorf("text = %q, want one three", words)
	}
}

func TestVersion_RejectsInvalidSegmentCounts(t *testing.T) {
	s := newScene(t)
	s.recordScan(t)
	s.putPage(t, "first")
	s.listener.take()
	for _, count := range []int{-1, 2} {
		_, err := s.versions.PutVersion(t.Context(), s.vault, ocr, plugin.TextPut{
			Path: scanPath, Key: "scan", Kind: kindRecognition, InputHash: s.getContentHash(),
			KeptSegmentCount: count, Segments: []domain.TextSegment{{Text: "second"}},
		})
		if !errors.Is(err, textdomain.ErrInvalidVersion) {
			t.Errorf("keeping %d segments: error = %v", count, err)
		}
		if _, words := s.getLiveVersion(t); words != "first" {
			t.Errorf("keeping %d segments: text = %q, want first", count, words)
		}
	}
	if changed := s.listener.take(); len(changed) != 0 {
		t.Errorf("reported changes = %v", changed)
	}
}

func TestRecordVersionRejectsInvalidVersions(t *testing.T) {
	s := newScene(t)
	ctx := t.Context()
	valid := plugin.TextPut{
		Path: scanPath, Key: "k", Kind: kindRecognition, InputHash: s.getContentHash(), Segments: []domain.TextSegment{{Text: "x"}},
	}
	with := func(change func(*plugin.TextPut)) plugin.TextPut {
		params := valid
		change(&params)
		return params
	}
	cases := map[string]struct {
		pluginID string
		params   plugin.TextPut
		want     error
	}{
		"a plugin that makes no text": {"org.numen.other", valid, textdomain.ErrNotTextPlugin},
		"no key":                      {ocr, with(func(p *plugin.TextPut) { p.Key = "" }), textdomain.ErrInvalidVersion},
		"no kind":                     {ocr, with(func(p *plugin.TextPut) { p.Kind = "" }), textdomain.ErrInvalidVersion},
		"no path":                     {ocr, with(func(p *plugin.TextPut) { p.Path = "" }), textdomain.ErrInvalidVersion},
		"a file that is not there":    {ocr, with(func(p *plugin.TextPut) { p.Path = "books/gone.pdf" }), textdomain.ErrInvalidVersion},
		"other content of no size":    {ocr, with(func(p *plugin.TextPut) { p.InputHash = domain.HashContent([]byte("other")) }), textdomain.ErrInvalidVersion},
		"no hash of content":          {ocr, with(func(p *plugin.TextPut) { p.InputHash, p.InputSize = "ab12", 5 }), textdomain.ErrInvalidVersion},
		"segments of no version kept": {ocr, with(func(p *plugin.TextPut) { p.KeptSegmentCount = 1 }), textdomain.ErrInvalidVersion},
		"a source that is not there":  {ocr, with(func(p *plugin.TextPut) { p.Source = "x/y" }), textdomain.ErrInvalidVersion},
		"itself as its source":        {ocr, with(func(p *plugin.TextPut) { p.Source = domain.NewTextVersionID(ocr, "k") }), textdomain.ErrInvalidVersion},
	}
	for name, c := range cases {
		if _, err := s.versions.PutVersion(ctx, s.vault, c.pluginID, c.params); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	params := valid
	params.Segments = []domain.TextSegment{{Text: "one"}, {Text: "two", LineConfidence: &domain.LineConfidence{Length: 1, Score: 2}}}
	if _, err := s.versions.PutVersion(ctx, s.vault, ocr, params); !errors.Is(err, textdomain.ErrInvalidVersion) {
		t.Errorf("invalid confidence error = %v", err)
	}
	if got := s.listener.take(); len(got) != 0 {
		t.Fatalf("a refused put reported %v", got)
	}
}

func (s *scene) getScanPut(words string) plugin.TextPut {
	return plugin.TextPut{
		Path: scanPath, Key: "scan", Kind: kindRecognition, InputHash: s.getContentHash(), InputSize: int64(len(s.files[scanPath])),
		Segments: []domain.TextSegment{{Text: words}},
	}
}

func (s *scene) moveScan(to string) {
	s.files[to] = s.files[scanPath]
	delete(s.files, scanPath)
}

func (s *scene) requireLiveText(t *testing.T, path, want string) {
	t.Helper()
	text, err := s.versions.Texts.GetLiveText(t.Context(), s.vault, path, domain.HashContent(s.files[path]))
	if err != nil || text.Text != want {
		t.Errorf("the live text of %s is %q (%v), want %q", path, text.Text, err, want)
	}
}

func TestAVersionBelongsToItsContentWhateverHappenedToTheFile(t *testing.T) {
	const renamed = "books/renamed.pdf"
	for name, change := range map[string]func(t *testing.T, s *scene){
		"the file was renamed and the index has the new path": func(t *testing.T, s *scene) {
			t.Helper()
			s.stores.SaveSource(t, domain.Source{FileStat: domain.FileStat{Path: renamed, Size: int64(len(s.files[scanPath])), ModTime: getFilesTime()}})
			s.moveScan(renamed)
		},
		"the file was renamed and the index does not have the new path": func(t *testing.T, s *scene) {
			t.Helper()
			s.moveScan(renamed)
		},
		"another file came to the path": func(t *testing.T, s *scene) {
			t.Helper()
			s.moveScan(renamed)
			s.files[scanPath] = []byte("%PDF scan, a second and longer printing")
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			put := s.getScanPut("scanned")
			change(t, s)

			version, err := s.versions.PutVersion(t.Context(), s.vault, ocr, put)

			if err != nil || version.InputHash != put.InputHash {
				t.Fatalf("PutVersion = %+v, %v, want the version of the content", version, err)
			}
			records := s.stores.ListRecords(t, "")
			if want := (textdomain.Root{Size: put.InputSize, Hash: put.InputHash}); len(records) != 1 || records[0].Root != want {
				t.Errorf("the records are %+v, want one with the root %+v", records, want)
			}
			s.requireLiveText(t, renamed, "scanned")
		})
	}
}

func TestAVersionWhoseContentNoFileHasWaitsForIt(t *testing.T) {
	const restored = "books/restored.pdf"
	s := newScene(t)
	content, put := s.files[scanPath], s.getScanPut("scanned")
	delete(s.files, scanPath)

	version, err := s.versions.PutVersion(t.Context(), s.vault, ocr, put)
	if err != nil || version.Path != "" {
		t.Fatalf("PutVersion = %+v, %v, want a version at no path", version, err)
	}

	s.files[restored] = content
	s.requireLiveText(t, restored, "scanned")
}

func TestLineConfidenceSurvivesPartialVersionsAndClearsOnEdit(t *testing.T) {
	s := newScene(t)
	ctx := t.Context()
	first := s.getScanPut("年 ")
	first.IsPartial = true
	first.Segments[0].LineConfidence = &domain.LineConfidence{Length: len("年"), Score: 0}
	if _, err := s.versions.PutVersion(ctx, s.vault, ocr, first); err != nil {
		t.Fatal(err)
	}
	whole := s.getScanPut("1986\n\n")
	whole.KeptSegmentCount = 1
	whole.Segments[0].LineConfidence = &domain.LineConfidence{Length: 4, Score: 0.875}
	version, err := s.versions.PutVersion(ctx, s.vault, ocr, whole)
	if err != nil {
		t.Fatal(err)
	}
	page, err := s.versions.Texts.GetTextPage(ctx, s.vault, scanPath, version.GetID(), "")
	if err != nil || !reflect.DeepEqual(page.Segments, append(first.Segments, whole.Segments...)) {
		t.Fatalf("combined segments = %+v, error = %v", page.Segments, err)
	}
	edited := slices.Clone(page.Segments)
	edited[1].Text = "1987\n\n"
	edit, err := s.versions.CreateEdit(ctx, s.vault, textdomain.Edit{
		PluginID: player, Path: scanPath, Source: version.GetID(), Segments: edited,
	})
	if err != nil {
		t.Fatal(err)
	}
	if edited[1].LineConfidence == nil {
		t.Error("the edit modified the caller's segments")
	}
	saved, err := s.versions.Texts.GetTextPage(ctx, s.vault, scanPath, edit.GetID(), "")
	if err != nil || len(saved.Segments) != 2 || saved.Segments[1].Text != edited[1].Text {
		t.Fatalf("saved edit = %+v, error = %v", saved.Segments, err)
	}
	for _, segment := range saved.Segments {
		if segment.LineConfidence != nil {
			t.Error("the edit retained a recognition score")
		}
	}
}

func TestATextGrowsWhileItsFileIsRenamed(t *testing.T) {
	const renamed = "books/renamed.pdf"
	s := newScene(t)
	first := s.getScanPut("one ")
	first.IsPartial = true
	if _, err := s.versions.PutVersion(t.Context(), s.vault, ocr, first); err != nil {
		t.Fatal(err)
	}
	second, whole := s.getScanPut("two"), s.getScanPut("")
	second.IsPartial, second.KeptSegmentCount = true, 1
	whole.Segments, whole.KeptSegmentCount = nil, 2
	s.moveScan(renamed)

	for _, put := range []plugin.TextPut{second, whole} {
		if _, err := s.versions.PutVersion(t.Context(), s.vault, ocr, put); err != nil {
			t.Fatal(err)
		}
	}

	s.requireLiveText(t, renamed, "one two")
	if files := s.stores.ListFiles(t); len(files) != 1 {
		t.Errorf("the files are %v, want the whole text alone", files)
	}
}

func TestAProofreadingOfATextIsStoredAfterTheFileWasRenamed(t *testing.T) {
	const renamed = "books/renamed.pdf"
	s := newScene(t)
	source, err := s.versions.PutVersion(t.Context(), s.vault, ocr, s.getScanPut("thw heron"))
	if err != nil {
		t.Fatal(err)
	}
	s.moveScan(renamed)

	if _, err := s.versions.PutVersion(t.Context(), s.vault, proofreader, plugin.TextPut{
		Path: scanPath, Key: "fixed", Kind: kindRecognition, Source: source.GetID(), InputHash: source.TextHash,
		Segments: []domain.TextSegment{{Text: "the heron"}},
	}); err != nil {
		t.Fatal(err)
	}

	s.requireLiveText(t, renamed, "the heron")
}

func TestEveryFileWithTheContentIsReported(t *testing.T) {
	const copied = "books/copy.pdf"
	s := newScene(t)
	s.recordScan(t)
	s.files[copied] = s.files[scanPath]
	s.stores.SaveSource(t, domain.Source{FileStat: domain.FileStat{Path: copied, Size: int64(len(s.files[scanPath])), ModTime: getFilesTime()}})
	put := s.getScanPut("one ")
	put.IsPartial = true

	for _, step := range []string{"a partial text", "the same text grown"} {
		if _, err := s.versions.PutVersion(t.Context(), s.vault, ocr, put); err != nil {
			t.Fatal(err)
		}
		if got, want := s.listener.take(), []string{copied, scanPath}; !slices.Equal(got, want) {
			t.Errorf("%s reported %v, want %v", step, got, want)
		}
		put.Segments = append(put.Segments, domain.TextSegment{Text: "two"})
	}
	s.requireLiveText(t, copied, "one two")
}

func TestRecordVersionRejectsAPropertyWithAnotherRoot(t *testing.T) {
	s := newScene(t)
	ctx := t.Context()
	s.files[talkPath] = []byte(talkNote)
	other := s.putTalkVersion(t, "other", "")
	property := domain.TextSourceProperty{Key: "url", Value: talkURL}
	cases := map[string]plugin.TextPut{
		"a property and a source": {
			Path: talkPath, Key: "k", Kind: kindRecognition,
			SourceProperty: property, Source: other.GetID(), InputHash: other.TextHash,
		},
		"a property and a source hash": {
			Path: talkPath, Key: "k", Kind: kindRecognition,
			SourceProperty: property, InputHash: domain.HashContent(s.files[talkPath]),
		},
	}
	for name, params := range cases {
		if _, err := s.versions.PutVersion(ctx, s.vault, ocr, params); !errors.Is(err, textdomain.ErrInvalidVersion) {
			t.Errorf("%s: got %v, want %v", name, err, textdomain.ErrInvalidVersion)
		}
	}
}

const (
	talkPath = "links/talk.md"
	talkURL  = "https://example.com/talk"
	talkNote = "---\ntype: link\nurl: " + talkURL + "\ntitle: A talk\n---\nNotes on the talk.\n"
)

func (s *scene) putTalkVersion(t *testing.T, key, text string) domain.TextVersion {
	t.Helper()
	ctx := t.Context()
	version, err := s.versions.PutVersion(ctx, s.vault, ocr, plugin.TextPut{
		Path: talkPath, Key: key, Kind: kindRecognition, Segments: []domain.TextSegment{{Text: text}},
		SourceProperty: domain.TextSourceProperty{Key: "url", Value: talkURL},
	})
	if err != nil {
		t.Fatal(err)
	}
	return version
}

func (s *scene) getTalkLive(t *testing.T) domain.TextVersionID {
	t.Helper()
	listing, err := s.versions.Texts.ListVersions(t.Context(), s.vault, talkPath, domain.HashContent(s.files[talkPath]))
	if err != nil {
		t.Fatal(err)
	}
	return listing.Live
}

func TestAPropertyVersionStaysLiveAfterAnEditElsewhereInTheNote(t *testing.T) {
	s := newScene(t)
	s.files[talkPath] = []byte(talkNote)
	version := s.putTalkVersion(t, "article", "The article.")
	if version.SourceProperty != (domain.TextSourceProperty{Key: "url", Value: talkURL}) || version.InputHash != "" {
		t.Fatalf("recorded %+v, want the url property and no source hash", version)
	}
	s.files[talkPath] = []byte(strings.Replace(talkNote, "title: A talk", "title: A long talk", 1) + "More notes.\n")
	if got := s.getTalkLive(t); got != version.GetID() {
		t.Fatalf("after an edit of the title and body the live version is %q, want %q", got, version.GetID())
	}
	text, err := s.versions.Texts.GetLiveText(t.Context(), s.vault, talkPath, domain.HashContent(s.files[talkPath]))
	if err != nil || text.Text != "The article." {
		t.Fatalf("live text %q (%v)", text.Text, err)
	}
}

func TestAPropertyVersionIsNotLiveOnceThePropertyChanges(t *testing.T) {
	s := newScene(t)
	s.files[talkPath] = []byte(talkNote)
	s.putTalkVersion(t, "article", "The article.")
	cases := map[string]string{
		"another url":    strings.Replace(talkNote, talkURL, "https://example.com/other", 1),
		"no url":         strings.Replace(talkNote, "url: "+talkURL+"\n", "", 1),
		"a url list":     strings.Replace(talkNote, "url: "+talkURL, "url:\n  - "+talkURL, 1),
		"no frontmatter": "Notes on the talk.\n",
	}
	for name, note := range cases {
		s.files[talkPath] = []byte(note)
		if got := s.getTalkLive(t); got != "" {
			t.Errorf("%s: the live version is %q, want none", name, got)
		}
	}
}

func TestRecordVersionStoresTheTextHashAndCreateTime(t *testing.T) {
	s := newScene(t)
	ctx := t.Context()
	params := plugin.TextPut{Path: scanPath, Key: "k", Kind: kindRecognition, InputHash: s.getContentHash()}
	params.Segments = []domain.TextSegment{{Text: "one"}}
	firstHash := getTextHash(t, params.Segments)
	first, err := s.versions.PutVersion(ctx, s.vault, ocr, params)
	if err != nil {
		t.Fatal(err)
	}
	params.Segments = append(params.Segments, domain.TextSegment{Text: "two"})
	secondHash := getTextHash(t, params.Segments)
	second, err := s.versions.PutVersion(ctx, s.vault, ocr, params)
	if err != nil {
		t.Fatal(err)
	}
	if first.TextHash != firstHash || second.TextHash != secondHash || !second.CreateTime.Equal(first.CreateTime) {
		t.Fatalf("versions %+v then %+v, want the text's hash each time and the first time", first, second)
	}
	if got := s.stores.ListFiles(t); !slices.Equal(got, []string{second.File}) {
		t.Fatalf("the files are %v, want that of the second text alone", got)
	}
}

func getTextHash(t *testing.T, segments []domain.TextSegment) string {
	t.Helper()
	lines, err := textfile.Encode(segments)
	if err != nil {
		t.Fatal(err)
	}
	return domain.HashContent(lines)
}

func TestGetTextPageReadsTheVersionFileInPages(t *testing.T) {
	s := newScene(t)
	s.requestText(t)
	page, err := s.versions.Texts.GetTextPage(t.Context(), s.vault, scanPath, s.getReaderVersion(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Segments) != 2 || page.NextCursor != "" || page.Segments[1].Selector != `{"page":2}` {
		t.Fatalf("page %+v, want both segments with their selectors and no next page", page)
	}
	if _, err := s.versions.Texts.GetTextPage(t.Context(), s.vault, scanPath, s.getReaderVersion(), "x"); !errors.Is(err, textdomain.ErrNoText) {
		t.Fatalf("a cursor that is no number: got %v, want ErrNoText", err)
	}
}
