package proofread

import (
	"context"
	"errors"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/domain/numbered"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/domain/settings"
	selectorcodec "github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/adapter/selector"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/testsupport"
)

const (
	ocrID    = "md.test.alpha"
	layerID  = "md.test.beta"
	speechID = "md.test.gamma"
	scanPath = "books/flywheel.pdf"
	talkPath = "talks/storage.wav"

	kindTranscript  domain.TextKind = "transcript"
	kindRecognition domain.TextKind = "recognition"
)

// scene is the proofreading over the versions other plugins made of a scan and a recording. vaults has the vault of
// every call for a folder or for texts.
type scene struct {
	folder *testsupport.Folder
	texts  *testsupport.Texts
	queue  *testsupport.Queue
	vaults []domain.VaultID
	model  *model
	config settings.Config
	run    *Proofreader
}

func newScene(t *testing.T) *scene {
	t.Helper()
	s := &scene{
		folder: testsupport.NewFolder(),
		texts:  testsupport.NewTexts(),
		queue:  &testsupport.Queue{},
		model:  newReplyModel(""),
		config: settings.DefaultConfig(),
	}
	s.run = New(Host{
		Store: func(id domain.VaultID) host.StoreWriter {
			s.vaults = append(s.vaults, id)
			return s.folder
		},
		GetTexts: func(id domain.VaultID) Texts {
			s.vaults = append(s.vaults, id)
			return s.texts
		},
		Queue: s.queue,
	}, GetProofreadKinds(), selectorcodec.Codec{}, s.model.ask, func() settings.Config { return s.config })
	return s
}

func (s *scene) addScan(t *testing.T) domain.TextVersion {
	t.Helper()
	rect := [][4]float32{{0.1, 0.1, 0.9, 0.2}}
	first, second := encodeSelector(t, numbered.Selector{Page: 1, Boxes: rect}), encodeSelector(t, numbered.Selector{Page: 2, Boxes: rect})
	scan := domain.TextVersion{Path: scanPath, PluginID: ocrID, Key: "recognition", Kind: kindRecognition, TextHash: "hash of the scan text"}
	s.texts.AddLiveVersion(scan, []domain.TextSegment{
		{Text: "A flywheel keeps energy ", Heading: "Storage", Selector: first},
		{Text: "in a rotor spinnig in a vacum.\n\n", Selector: first},
		{Text: "Pumped storage lifts water.\n\n", Selector: second},
	})
	return scan
}

func (s *scene) addTalk(t *testing.T, lines ...string) domain.TextVersion {
	t.Helper()
	parts := make([]domain.TextSegment, len(lines))
	for i, line := range lines {
		parts[i] = domain.TextSegment{Text: line + "\n", Selector: encodeSelector(t, numbered.Selector{T: []float64{float64(i), float64(i + 1)}})}
	}
	talk := domain.TextVersion{Path: talkPath, PluginID: speechID, Key: "heard", Kind: kindTranscript, TextHash: "hash of the talk text"}
	s.texts.AddLiveVersion(talk, parts)
	return talk
}

func (s *scene) readPutText(t *testing.T) string {
	t.Helper()
	if len(s.texts.Puts) != 1 {
		t.Fatalf("the versions put are %+v, want one", s.texts.Puts)
	}
	content, isThere := s.folder.Files[s.texts.Puts[0].File]
	if !isThere {
		t.Fatalf("the folder has no file %s", s.texts.Puts[0].File)
	}
	return string(content)
}

func getRows(prompt string, replace func(number, text string) string) string {
	var rows []string
	for _, segment := range strings.Split(prompt, numbered.Opens)[1:] {
		number, text, _ := strings.Cut(segment, numbered.Closes)
		text = strings.TrimSpace(text)
		if fixed := replace(number, text); fixed != text {
			rows = append(rows, number+"|"+fixed)
		}
	}
	return strings.Join(rows, "\n")
}

func TestProofreadAddsTheVersionMadeFromTheScan(t *testing.T) {
	s := newScene(t)
	scan := s.addScan(t)
	s.texts.PutVersionResult = domain.TextVersion{Path: scanPath, Key: "recorded"}
	s.model.script = func(prompt string) string {
		return getRows(prompt, func(_, text string) string {
			return strings.NewReplacer("spinnig", "spinning", "vacum", "vacuum").Replace(text)
		})
	}

	res, err := s.run.Proofread(t.Context(), Request{Path: scanPath, Source: scan.GetID()})
	if err != nil {
		t.Fatal(err)
	}

	if want := (Result{Lines: 3, Corrected: 1, Version: s.texts.PutVersionResult}); res != want {
		t.Errorf("result %+v, want %+v", res, want)
	}
	wantPut := host.TextPut{
		Path: scanPath, Key: "proofread-68a61ef65fa44fc3", Source: "md.test.alpha/recognition", Kind: ProofreadingKind,
		InputHash: "hash of the scan text", File: "proofread-68a61ef65fa44fc3.jsonl",
	}
	if !slices.Equal(s.texts.Puts, []host.TextPut{wantPut}) {
		t.Errorf("the versions put are %+v, want %+v", s.texts.Puts, wantPut)
	}
	wantText := `{"text":"A flywheel keeps energy ","heading":"Storage","selector":{"page":1,"boxes":[[0.1,0.1,0.9,0.2]]}}
{"text":"in a rotor spinning in a vacuum.\n\n","selector":{"page":1,"boxes":[[0.1,0.1,0.9,0.2]]}}
{"text":"Pumped storage lifts water.\n\n","selector":{"page":2,"boxes":[[0.1,0.1,0.9,0.2]]}}
`
	if got := s.readPutText(t); got != wantText {
		t.Errorf("the corrected text is %s, want %s", got, wantText)
	}
	if len(s.model.prompts) != 2 {
		t.Errorf("asked %d times, want once a page", len(s.model.prompts))
	}
}

func TestProofreadReadsTheLiveVersionUnlessTheRequestNamesAnother(t *testing.T) {
	s := newScene(t)
	scan := s.addScan(t)
	layer := domain.TextVersion{Path: scanPath, PluginID: layerID, Key: "layer", Kind: kindRecognition, TextHash: "hash of the layer text"}
	s.texts.AddLiveVersion(layer, []domain.TextSegment{{Text: "A flywheel keeps energy."}})

	for _, source := range []domain.TextVersionID{"", scan.GetID(), layer.GetID()} {
		if _, err := s.run.Proofread(t.Context(), Request{Path: scanPath, Source: source}); err != nil {
			t.Fatalf("Proofread of %q: %v", source, err)
		}
	}

	var read []domain.TextVersionID
	for _, put := range s.texts.Puts {
		read = append(read, put.Source)
	}
	if want := []domain.TextVersionID{layer.GetID(), scan.GetID(), layer.GetID()}; !slices.Equal(read, want) {
		t.Errorf("the versions read are %q, want %q", read, want)
	}
}

func TestProofreadReleasesTheTurnItGot(t *testing.T) {
	modelErr := errors.New("the model is away")
	for name, failure := range map[string]error{"a finished run": nil, "a failed run": modelErr} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			scan := s.addScan(t)
			s.model.failure = failure

			if _, err := s.run.Proofread(t.Context(), Request{Path: scanPath, Source: scan.GetID()}); !errors.Is(err, failure) {
				t.Fatalf("got %v, want %v", err, failure)
			}

			if len(s.queue.Works) != 1 || !s.queue.Works[0].IsUserStarted || s.queue.Releases != 1 {
				t.Errorf("the works are %+v with %d released turns, want one work of the user and its turn released", s.queue.Works, s.queue.Releases)
			}
		})
	}
}

func TestProofreadJoinsARunOfCues(t *testing.T) {
	s := newScene(t)
	talk := s.addTalk(t, "pumped storage lifts", "water to an upper reservoir", "and lets it fall")
	s.model.script = func(prompt string) string {
		if strings.Contains(prompt, numbered.Opens+"1"+numbered.Closes) {
			return "1-2|Pumped storage lifts water to an upper reservoir."
		}
		return ""
	}

	if _, err := s.run.Proofread(t.Context(), Request{Path: talkPath, Source: talk.GetID()}); err != nil {
		t.Fatal(err)
	}

	want := `{"text":"Pumped storage lifts water to an upper reservoir.\n","selector":{"t":[0,2]}}
{"text":"and lets it fall\n","selector":{"t":[2,3]}}
`
	if got := s.readPutText(t); got != want {
		t.Errorf("the corrected text is %s, want %s", got, want)
	}
}

func TestProofread_PromptsLongTranscriptByWindow(t *testing.T) {
	s := newScene(t)
	s.config = settings.Config{BatchSize: 2, Overlap: 1, InFlight: 1, MaxEditDistance: s.config.MaxEditDistance}
	talk := s.addTalk(t, "one", "two", "three", "four", "five")
	s.model.script = func(prompt string) string {
		return getRows(prompt, func(_, text string) string { return text + "!" })
	}

	res, err := s.run.Proofread(t.Context(), Request{Path: talkPath, Source: talk.GetID()})
	if err != nil {
		t.Fatal(err)
	}

	want := `{"text":"one!\n","selector":{"t":[0,1]}}
{"text":"two!\n","selector":{"t":[1,2]}}
{"text":"three!\n","selector":{"t":[2,3]}}
{"text":"four!\n","selector":{"t":[3,4]}}
{"text":"five!\n","selector":{"t":[4,5]}}
`
	if got := s.readPutText(t); got != want || res.Corrected != 5 {
		t.Errorf("the transcript is %s after %+v, want %s", got, res, want)
	}
}

func TestProofread_ErrorsOnUnreadableInput(t *testing.T) {
	s := newScene(t)
	s.run.kinds = map[domain.TextKind]bool{kindRecognition: true}
	article := domain.TextVersion{Path: "notes/article.url", PluginID: layerID, Key: "article", Kind: "article"}
	s.texts.AddLiveVersion(article, []domain.TextSegment{{Text: "words"}})
	unsupported := string(article.GetID()) + " is article text: the plugin does not proofread this text kind"

	for name, req := range map[string]struct {
		request Request
		want    string
	}{
		"a file with no text":     {Request{Path: talkPath}, talkPath + ": the file has no text to proofread"},
		"an article":              {Request{Path: article.Path, Source: article.GetID()}, unsupported},
		"a live version, article": {Request{Path: article.Path}, unsupported},
		"a version not there":     {Request{Path: scanPath, Source: ocrID + "/gone"}, ocrID + "/gone of " + scanPath + ": " + host.ErrNotExist.Error()},
	} {
		if _, err := s.run.Proofread(t.Context(), req.request); err == nil || err.Error() != req.want {
			t.Errorf("%s: got %v, want %s", name, err, req.want)
		}
	}
}

func TestAFailureOfTheModelIsShownAsATask(t *testing.T) {
	s := newScene(t)
	scan := s.addScan(t)
	s.model.failure = errors.New("the model is away")

	_, err := s.run.Proofread(t.Context(), Request{Path: scanPath, Source: scan.GetID()})

	if !errors.Is(err, s.model.failure) {
		t.Fatalf("got %v", err)
	}
	want := host.Task{
		ID: "proofread::" + scanPath, Title: "task.proofread", Params: map[string]string{"file": "flywheel.pdf"}, Detail: scanPath, TotalCount: 3,
		FailureReason: "the model is away", IsUserStarted: true,
	}
	if last := s.queue.Reports[len(s.queue.Reports)-1]; !reflect.DeepEqual(last, want) || len(s.queue.Finished) != 0 {
		t.Errorf("the last report is %+v with the finished tasks %v, want %+v and none", last, s.queue.Finished, want)
	}
	if len(s.texts.Puts) != 0 || len(s.folder.Files) != 0 {
		t.Errorf("a failed proofreading put %+v and wrote %v", s.texts.Puts, s.folder.Files)
	}
}

func TestATaskThatFailsForAKnownReasonHoldsTheKeyOfItsSentence(t *testing.T) {
	const article = "notes/article.url"
	for name, one := range map[string]struct {
		path, key string
		params    map[string]string
	}{
		"no connection": {scanPath, "error.noConnection", map[string]string{"file": "flywheel.pdf"}},
		"no text":       {talkPath, "error.noText", map[string]string{"file": path.Base(talkPath), "path": talkPath}},
		"an article": {
			article, "error.unsupportedKind", map[string]string{"file": "article.url", "version": layerID + "/article", "kind": "article"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			s.run.kinds = map[domain.TextKind]bool{kindRecognition: true}
			s.addScan(t)
			s.texts.AddLiveVersion(domain.TextVersion{Path: article, PluginID: layerID, Key: "article", Kind: "article"}, nil)
			s.model.failure = ErrNoConnection

			if _, err := s.run.Proofread(t.Context(), Request{Path: one.path}); err == nil {
				t.Fatal("the proofreading succeeded")
			}

			if last := s.queue.Reports[len(s.queue.Reports)-1]; last.FailureReason != one.key || !maps.Equal(last.Params, one.params) {
				t.Errorf("the last report is %+v, want %s of %v", last, one.key, one.params)
			}
		})
	}
}

func TestProofreadReadsAndWritesInTheVaultTheRequestNames(t *testing.T) {
	s := newScene(t)
	scan := s.addScan(t)

	if _, err := s.run.Proofread(t.Context(), Request{Vault: "Chemistry", Path: scanPath, Source: scan.GetID()}); err != nil {
		t.Fatal(err)
	}

	if want := []domain.VaultID{"Chemistry", "Chemistry"}; !slices.Equal(s.vaults, want) {
		t.Errorf("the folder and the texts are of the vaults %v, want %v", s.vaults, want)
	}
	if want := []string{"proofread:Chemistry:" + scanPath}; !slices.Equal(s.queue.Finished, want) {
		t.Errorf("the finished tasks are %v, want %v", s.queue.Finished, want)
	}
}

func TestACanceledRunFinishesItsTaskAndReportsNoFailure(t *testing.T) {
	s := newScene(t)
	scan := s.addScan(t)
	s.queue.FinishErr = errors.New("finish failed on cancel")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.run.Proofread(ctx, Request{Path: scanPath, Source: scan.GetID()})

	if !errors.Is(err, context.Canceled) || errors.Is(err, s.queue.FinishErr) {
		t.Errorf("the canceled run returned %v, want %v alone", err, context.Canceled)
	}
	if len(s.queue.Reports) != 0 || !slices.Equal(s.queue.Finished, []string{"proofread::" + scanPath}) {
		t.Errorf("the canceled run reported %+v and finished %v, want its task finished", s.queue.Reports, s.queue.Finished)
	}
}

func TestAFailureThatCannotBeReportedIsReturnedWithTheErrorOfTheReport(t *testing.T) {
	s := newScene(t)
	s.queue.ReportErr = errors.New("report failed")

	if _, err := s.run.Proofread(t.Context(), Request{Path: talkPath}); !errors.Is(err, errNoText) || !errors.Is(err, s.queue.ReportErr) {
		t.Errorf("got %v, want %v and %v", err, errNoText, s.queue.ReportErr)
	}
}

func TestAnErrorOfTheHostEndsTheProofreading(t *testing.T) {
	hostErr := errors.New("the host is away")
	for name, one := range map[string]struct {
		path     string
		fail     func(s *scene)
		wantPuts int
	}{
		"the list of versions":    {path: scanPath, fail: func(s *scene) { s.texts.ListErr = hostErr }},
		"the text":                {path: scanPath, fail: func(s *scene) { s.texts.ReadErr = hostErr }},
		"the turn":                {path: scanPath, fail: func(s *scene) { s.queue.EnqueueErr = hostErr }},
		"the first report":        {path: scanPath, fail: func(s *scene) { s.queue.ReportErr, s.queue.ReportErrAt = hostErr, 1 }},
		"the report of a page":    {path: scanPath, fail: func(s *scene) { s.queue.ReportErr, s.queue.ReportErrAt = hostErr, 2 }},
		"the report of a window":  {path: talkPath, fail: func(s *scene) { s.queue.ReportErr, s.queue.ReportErrAt = hostErr, 2 }},
		"the file":                {path: scanPath, fail: func(s *scene) { s.folder.Err = hostErr }},
		"the version":             {path: scanPath, fail: func(s *scene) { s.texts.PutErr = hostErr }},
		"the end of the turn":     {path: scanPath, fail: func(s *scene) { s.queue.ReleaseErr = hostErr }, wantPuts: 1},
		"the finish of the tasks": {path: scanPath, fail: func(s *scene) { s.queue.FinishErr = hostErr }, wantPuts: 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			s.addScan(t)
			s.addTalk(t, "one", "two")
			one.fail(s)

			res, err := s.run.Proofread(t.Context(), Request{Path: one.path})

			if !errors.Is(err, hostErr) {
				t.Errorf("got %v, want %v", err, hostErr)
			}
			if len(s.texts.Puts) != one.wantPuts || res.Lines != 3*one.wantPuts {
				t.Errorf("put %+v with the result %+v, want %d versions", s.texts.Puts, res, one.wantPuts)
			}
		})
	}
}

func TestReadPartsPaginationAndCorrectWindows(t *testing.T) {
	paged := testsupport.NewTexts()
	version := domain.TextVersion{Path: scanPath, PluginID: ocrID, Key: "recognition"}
	paged.Pages[testsupport.VersionAddress{Path: scanPath, ID: version.GetID()}] = map[string]host.TextPage{
		"":   {Segments: []domain.TextSegment{{Text: "a"}}, NextCursor: "p2"},
		"p2": {Segments: []domain.TextSegment{{Text: "b"}}, NextCursor: "p2"},
	}
	parts, err := ReadParts(t.Context(), paged, version)
	if err != nil || len(parts) != 2 || parts[0].Text != "a" || parts[1].Text != "b" {
		t.Errorf("ReadParts = %+v, %v", parts, err)
	}

	s := newScene(t)
	scan := s.addScan(t)
	s.model.script = func(string) string { return "999|invented" }
	scanRes, err := s.run.Proofread(t.Context(), Request{Path: scanPath, Source: scan.GetID()})
	if err != nil || scanRes.Uncorrected != 2 {
		t.Errorf("scan with an invented line = %+v, %v", scanRes, err)
	}
	if len(s.queue.Reports) != 3 ||
		s.queue.Reports[0].TotalCount != 3 || s.queue.Reports[0].CompletedCount != 0 ||
		s.queue.Reports[1].CompletedCount != 2 ||
		s.queue.Reports[2].CompletedCount != 3 {
		t.Errorf("scan task reports = %+v", s.queue.Reports)
	}

	s.config = settings.Config{BatchSize: 2, Overlap: 1, InFlight: 2, MaxEditDistance: s.config.MaxEditDistance}
	talk := s.addTalk(t, "one", "two", "three", "four", "five")
	s.queue.Reports = nil
	s.model.prompts = nil
	s.model.script = func(string) string { return "999|invented" }
	speechRes, err := s.run.Proofread(t.Context(), Request{Path: talkPath, Source: talk.GetID()})
	if err != nil || speechRes.Uncorrected != 4 {
		t.Errorf("speech with an invented line = %+v, %v", speechRes, err)
	}
	if len(s.queue.Reports) != 3 || s.queue.Reports[1].CompletedCount != 3 || s.queue.Reports[2].CompletedCount != 5 {
		t.Errorf("speech task reports = %+v", s.queue.Reports)
	}

	// A joined run reaching the end of the first window advances next past its last line.
	s.config = settings.Config{BatchSize: 2, Overlap: 1, InFlight: 1, MaxEditDistance: s.config.MaxEditDistance}
	s.model.prompts = nil
	s.model.script = func(prompt string) string {
		if strings.Contains(prompt, numbered.Opens+"1"+numbered.Closes) {
			return "1-2|joined one and two"
		}
		return getRows(prompt, func(_, text string) string { return text + "!" })
	}
	joinedRes, err := s.run.Proofread(t.Context(), Request{Path: talkPath, Source: talk.GetID()})
	if err != nil || joinedRes.Corrected != 4 {
		t.Errorf("joined window res = %+v, %v", joinedRes, err)
	}

	// Direct calls to correctSpeech and correctScan verify start line 1 and zero uncorrected on error.
	s.model.script = func(prompt string) string {
		return getRows(prompt, func(_, text string) string { return text + "!" })
	}
	var task host.Task
	correctedLines, uncorr, err := s.run.correctSpeech(t.Context(), []numbered.Line{
		{Number: 0, Text: "zero"},
		{Number: 1, Text: "one"},
	}, &task)
	if err != nil || uncorr != 0 || !reflect.DeepEqual(correctedLines, []numbered.Line{{Number: 1, Last: 1, Text: "one!"}}) {
		t.Errorf("correctSpeech from 1 = %+v, %d, %v", correctedLines, uncorr, err)
	}

	s.model.failure = errors.New("ask boom")
	if _, uncorr, err := s.run.correctSpeech(t.Context(), []numbered.Line{{Number: 1, Text: "one"}}, &task); err == nil || uncorr != 0 {
		t.Errorf("correctSpeech error = %d, %v", uncorr, err)
	}
	if _, uncorr, err := s.run.correctScan(t.Context(), []numbered.Batch{{Number: 1, Lines: []numbered.Line{{Number: 1, Text: "one"}}}}, &task); err == nil || uncorr != 0 {
		t.Errorf("correctScan error = %d, %v", uncorr, err)
	}
}

func TestFailuresOfOnePathInTwoVaultsAreShownAsTwoTasks(t *testing.T) {
	s := newScene(t)
	var shown []string
	for _, vault := range []domain.VaultID{"Physics", "Chemistry"} {
		if _, err := s.run.Proofread(t.Context(), Request{Vault: vault, Path: scanPath}); !errors.Is(err, errNoText) {
			t.Fatalf("the proofreading in %s returned %v, want %v", vault, err, errNoText)
		}
	}
	for _, task := range s.queue.Reports {
		shown = append(shown, task.ID)
	}

	if want := []string{"proofread:Physics:" + scanPath, "proofread:Chemistry:" + scanPath}; !slices.Equal(shown, want) {
		t.Errorf("the tasks shown are %v, want %v", shown, want)
	}
}
