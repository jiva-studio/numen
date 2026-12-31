package transcribe_test

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/recordingsound"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/hosttasks"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/priority"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/recognize"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/requests"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/runs"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/transcribe"
)

const (
	lectures = domain.VaultID("Lectures")
	heron    = "birds/heron.wav"
)

var (
	errNoModel = errors.New("the model is not there")
	errDecoder = errors.New("no layer 7")
)

// shelf is the models of the device. While missing is set the model is not there, and a wait for it fails with waitErr.
type shelf struct {
	recognizer *testsupport.Recognizer
	missing    bool
	waitErr    error
	useErr     error
}

func (s *shelf) Check(context.Context, language.Language) error {
	if s.missing {
		return errNoModel
	}
	return nil
}

func (s *shelf) Wait(context.Context, language.Language) error { return s.waitErr }

func (s *shelf) Use(context.Context, language.Language) (ports.Recognizer, func(), error) {
	return s.recognizer, func() {}, s.useErr
}

// scene is the plugin over one vault. onOpen, which may be nil, is called with each recording that is opened, and onReport with each
// error that is reported.
type scene struct {
	*transcribe.Transcriber
	runs       *runs.Registry
	space      *testsupport.Space
	queue      *testsupport.Queue
	shelf      *shelf
	dictations *priority.Dictations
	files      *countedFiles
	tag        string
	ended      chan string
	onOpen     func()
	onReport   func()

	mu       sync.Mutex
	reported []error
}

func newScene(t *testing.T) *scene {
	t.Helper()
	s := &scene{
		space: testsupport.NewSpace(lectures), queue: testsupport.NewQueue(), dictations: &priority.Dictations{},
		shelf: &shelf{recognizer: &testsupport.Recognizer{}}, tag: "ru",
	}
	s.space.Vault.SetFile(heron, testsupport.EncodeWAV(16000, 10_000))
	s.restart(t)
	return s
}

func (s *scene) restart(t *testing.T) {
	t.Helper()
	spaces := testsupport.NewSpaces(s.space)
	s.files = &countedFiles{Spaces: spaces}
	ended := make(chan string, 16)
	s.ended = ended
	report := func(_ string, err error) {
		if s.onReport != nil {
			s.onReport()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.reported = append(s.reported, err)
	}
	s.runs = runs.New()
	tasks := hosttasks.New(s.queue, report)
	openRecording := func(raw []byte) (recognize.Recording, error) {
		if s.onOpen != nil {
			s.onOpen()
		}
		recording, err := recordingsound.Open(raw)
		if err != nil {
			return nil, err
		}
		return recording, nil
	}
	getFolder := func(id domain.VaultID) ports.Folder { return spaces.Get(id).Folder }
	getTexts := func(id domain.VaultID) host.TextVersions { return spaces.Get(id).Texts }
	recognition := recognize.New(recognize.Deps{
		Files: s.files,
		GetVault: func(id domain.VaultID) recognize.Vault {
			return recognize.Vault{Folder: getFolder(id), Texts: getTexts(id)}
		},
		Queue: s.queue, Format: transcriptjson.Codec{}, Models: s.shelf, OpenRecording: openRecording, Tasks: tasks,
		WaitForDictations: s.dictations.WaitForDictations, LockContent: s.runs.LockContent,
	})
	s.Transcriber = transcribe.New(transcribe.Deps{
		Files: shownFiles{spaces}, GetTexts: getTexts, Tasks: tasks, Runs: s.runs,
		Requests:   requests.New(getFolder, transcriptjson.Codec{}, report),
		CheckModel: s.shelf.Check,
		CheckPending: func(ctx context.Context, spoken language.Language, _ domain.VaultID) bool {
			return s.shelf.Check(ctx, spoken) == nil
		},
		CheckSound: func(raw []byte) error {
			_, err := openRecording(raw)
			return err
		},
		GetLanguage: func() string { return s.tag }, Transcribe: recognition.Transcribe,
		NotifyRunEnd: func(_ context.Context, _ domain.VaultID, path string) { ended <- path },
		Report:       report,
	})
	t.Cleanup(s.runs.Close)
}

// countedFiles records how many files were read, and how many at once at most.
type countedFiles struct {
	testsupport.Spaces
	open, most, count atomic.Int32
}

func (f *countedFiles) ReadFile(ctx context.Context, vault domain.VaultID, path string) ([]byte, error) {
	f.most.Store(max(f.most.Load(), f.open.Add(1)))
	defer f.count.Add(1)
	defer f.open.Add(-1)
	// A read lasts long enough for the other runs to come.
	for range 1000 {
		runtime.Gosched()
	}
	return f.Spaces.ReadFile(ctx, vault, path)
}

type shownFiles struct{ testsupport.Spaces }

func (f shownFiles) GetShownVaultID(ctx context.Context) (domain.VaultID, error) {
	return f.GetActiveVaultID(ctx)
}

func (s *scene) transcribe(t *testing.T) {
	t.Helper()
	if err := s.Start(t.Context(), "", heron); err != nil {
		t.Fatal(err)
	}
	<-s.ended
}

func (s *scene) startAutomatic(t *testing.T, path string, retry func()) (transcribe.State, error) {
	t.Helper()
	spoken, err := language.Find(s.tag)
	if err != nil {
		t.Fatal(err)
	}
	return s.StartInBackground(t.Context(), lectures, path, spoken, retry)
}

func (s *scene) getKey(tag string) string {
	return domain.HashContent([]byte(s.space.Vault.GetContent(heron))) + "-" + tag
}

func (s *scene) getText(key string) string {
	var words []string
	for _, segment := range s.space.Texts.ListSegments(heron, key) {
		words = append(words, strings.TrimSpace(segment.Text))
	}
	return strings.Join(words, ", ")
}

func (s *scene) checkSelectors(t *testing.T, want ...domain.Selector) {
	t.Helper()
	segments := s.space.Texts.ListSegments(heron, s.getKey("ru"))
	for _, one := range want {
		if !slices.ContainsFunc(segments, func(segment domain.TextSegment) bool { return segment.Selector == one }) {
			t.Errorf("no segment has the time %s: %+v", one, segments)
		}
	}
}

const wholeText = "second 1, second 2, second 3, second 4, second 5, second 6, second 7, second 8, second 9, second 10"

func TestARecordingBecomesATranscriptThatGrowsDuringTheRun(t *testing.T) {
	s := newScene(t)

	s.transcribe(t)

	key := s.getKey("ru")
	if got := s.getText(key); got != wholeText {
		t.Errorf("the transcript is %q", got)
	}
	s.checkSelectors(t, `{"t":[0.1,0.9]}`)
	var partials []bool
	for _, put := range s.space.Texts.ListPuts() {
		partials = append(partials, put.IsPartial)
		if put.Kind != "transcript" || put.Path != heron || put.Key != key || put.InputHash+"-ru" != key {
			t.Errorf("the version is %+v", put)
		}
	}
	if want := []bool{true, true, true, false}; !slices.Equal(partials, want) {
		t.Errorf("the versions are partial: %v, want %v", partials, want)
	}
	if names := s.space.Folder.ListNames(); len(names) != 0 {
		t.Errorf("the folder keeps %v", names)
	}
	if tasks := s.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks %+v stay", tasks)
	}
	if works, releases := s.queue.ListWorks(); len(works) != 1 || !works[0].IsUserStarted || releases != 1 {
		t.Errorf("the queue had %+v and %d releases", works, releases)
	}
	if s.shelf.recognizer.CountOpen() != 0 || !slices.Equal(s.shelf.recognizer.ListOpened(), []string{"file ru"}) {
		t.Errorf("the recognitions are %v, %d open", s.shelf.recognizer.ListOpened(), s.shelf.recognizer.CountOpen())
	}
}

func TestARecordingAtAnotherRateIsHeardWhole(t *testing.T) {
	s := newScene(t)
	s.space.Vault.SetFile(heron, testsupport.EncodeWAV(44100, 10_000))

	s.transcribe(t)

	if got := s.getText(s.getKey("ru")); got != wholeText {
		t.Errorf("the transcript is %q", got)
	}
}

func TestAFileIsRefusedAtTheStartWhereItCannotBeTranscribed(t *testing.T) {
	for name, set := range map[string]func(*scene) string{
		"a format that is not read": func(s *scene) string {
			s.space.Vault.SetFile("birds/heron.ogg", "OggS")
			return "birds/heron.ogg"
		},
		"a damaged file": func(s *scene) string {
			s.space.Vault.SetFile(heron, "no sound at all")
			return heron
		},
		"a language with no model": func(s *scene) string { s.tag = "la"; return heron },
		"a model that is missing":  func(s *scene) string { s.shelf.missing = true; return heron },
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t)
			err := s.Start(t.Context(), "", set(s))
			if !errors.Is(err, transcribe.ErrCannotStart) {
				t.Errorf("the start returned %v, want ErrCannotStart", err)
			}
			if len(s.queue.ListReports()) != 0 || len(s.space.Folder.ListNames()) != 0 {
				t.Error("the refused file left a task or a request")
			}
		})
	}
}

func TestARunThatStoppedGoesOnFromItsLastStoredPieceInTheNextProcess(t *testing.T) {
	s := newScene(t)
	reached := make(chan struct{})
	s.shelf.recognizer.OnPiece = func(number int) error {
		if number == 6 {
			close(reached)
			end := s.dictations.StartDictation()
			_ = end
		}
		return nil
	}
	if err := s.Start(t.Context(), "", heron); err != nil {
		t.Fatal(err)
	}
	<-reached
	s.runs.Close()
	key := s.getKey("ru")
	if got := s.getText(key); got != "second 1, second 2, second 3, second 4" {
		t.Fatalf("the stopped run kept %q", got)
	}

	s.dictations, s.shelf.recognizer, s.tag = &priority.Dictations{}, &testsupport.Recognizer{}, "en"
	s.restart(t)
	if err := s.Resume(t.Context(), lectures); err != nil {
		t.Fatal(err)
	}
	<-s.ended

	// The recognizer counts from where the run went on.
	want := "second 1, second 2, second 3, second 4, second 1, second 2, second 3, second 4, second 5, second 6"
	if got := s.getText(key); got != want {
		t.Errorf("the transcript is %q, want %q", got, want)
	}
	s.checkSelectors(t, `{"t":[4.1,4.9]}`, `{"t":[9.1,9.9]}`)
	if names := s.space.Folder.ListNames(); len(names) != 0 {
		t.Errorf("the folder keeps %v", names)
	}
}

func TestARecordingWaitsBetweenPiecesWhileADictationRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScene(t)
		var endDictation func()
		pieces := make(chan int, 16)
		s.shelf.recognizer.OnPiece = func(number int) error {
			pieces <- number
			if number == 2 {
				endDictation = s.dictations.StartDictation()
			}
			return nil
		}
		if err := s.Start(t.Context(), "", heron); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if len(pieces) != 2 || len(s.ended) != 0 {
			t.Fatalf("%d pieces were recognized, want the 2 before the dictation", len(pieces))
		}
		endDictation()
		<-s.ended
		if got := s.getText(s.getKey("ru")); got != wholeText {
			t.Errorf("the transcript is %q", got)
		}
	})
}

func TestARunReleasesItsTurnToWaitingWorkAfterEachBatch(t *testing.T) {
	s := newScene(t)
	s.queue.SetContended()

	s.transcribe(t)

	if works, releases := s.queue.ListWorks(); len(works) != 3 || releases != 3 {
		t.Errorf("the run had %d turns and %d releases, want 3", len(works), releases)
	}
}

func TestAnAutomaticRunSkipsARecordingWithATranscriptOfAnyPlugin(t *testing.T) {
	for isPartial, want := range map[bool]transcribe.State{false: transcribe.StateDone, true: transcribe.StateStarted} {
		s := newScene(t)
		s.space.Texts.SetVersions(heron, "", domain.TextVersion{PluginID: "org.example.other", Key: "abc", Kind: "transcript", IsPartial: isPartial})
		state, err := s.startAutomatic(t, heron, nil)
		if state != want || err != nil {
			t.Errorf("with a partial transcript %v the start is %v, %v, want %v", isPartial, state, err, want)
		}
	}
}

func TestAResumedRunSkipsARecordingWithATranscriptOfAnotherPlugin(t *testing.T) {
	s := newScene(t)
	s.space.Folder.SetFile("requests.json", `{"requests":[{"path":"`+heron+`","language":"ru"}]}`)
	s.space.Texts.SetVersions(heron, "", domain.TextVersion{PluginID: "org.example.other", Key: "abc", Kind: "transcript"})

	if err := s.Resume(t.Context(), lectures); err != nil {
		t.Fatal(err)
	}
	<-s.ended

	if opened := s.shelf.recognizer.ListOpened(); len(opened) != 0 {
		t.Errorf("the recording was transcribed again: %v", opened)
	}
	if names := s.space.Folder.ListNames(); len(names) != 0 {
		t.Errorf("the request stays in %v", names)
	}
}

func TestTheRecordingsOfAVaultAreReadOneAtATime(t *testing.T) {
	const recordings = uint32(8)
	s := newScene(t)
	release := s.queue.Hold()
	for i := range recordings {
		path := fmt.Sprintf("birds/%d.wav", i)
		s.space.Vault.SetFile(path, testsupport.EncodeWAV(16000, 100+i))
		if _, err := s.startAutomatic(t, path, nil); err != nil {
			t.Fatal(err)
		}
	}
	for s.files.count.Load() < int32(recordings) {
		runtime.Gosched()
	}
	if most := s.files.most.Load(); most != 1 {
		t.Errorf("%d recordings were read at once", most)
	}
	release()
	for range recordings {
		<-s.ended
	}
}

func readPastTheEnd(piece int) error {
	errs := make([]error, piece)
	return errs[piece]
}

func TestAPanicEndsTheRunAsAFailedTaskAndIsNotResumed(t *testing.T) {
	s := newScene(t)
	s.shelf.recognizer.OnPiece = readPastTheEnd

	s.transcribe(t)

	if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason != "error.notTranscribed" {
		t.Errorf("the tasks are %+v, want one that failed", tasks)
	} else if tasks[0].TextSubject != (host.TextSubject{VaultID: lectures, Path: heron, Kind: "transcript"}) {
		t.Errorf("the failed task names %v, want the transcript of %s", tasks[0].TextSubject, heron)
	}
	if names := s.space.Folder.ListNames(); slices.Contains(names, "requests.json") {
		t.Errorf("the request stays in %v", names)
	}
}

func TestARecordingWhoseDecoderPanicsIsRefusedAtTheStart(t *testing.T) {
	s := newScene(t)
	s.onOpen = func() { s.shelf.waitErr = readPastTheEnd(0) }
	if err := s.Start(t.Context(), "", heron); !errors.Is(err, transcribe.ErrCannotStart) {
		t.Errorf("the start returned %v, want ErrCannotStart", err)
	}
}

func TestAnAutomaticRunWhoseModelIsNotDownloadedIsTriedAgain(t *testing.T) {
	s := newScene(t)
	s.shelf.waitErr = errNoModel
	isRetried := false
	if _, err := s.startAutomatic(t, heron, func() { isRetried = true }); err != nil {
		t.Fatal(err)
	}
	<-s.ended
	if !isRetried || len(s.queue.ListTasks()) != 0 || len(s.space.Folder.ListNames()) != 0 {
		t.Errorf("retried %v, tasks %+v, files %v", isRetried, s.queue.ListTasks(), s.space.Folder.ListNames())
	}
	if works, _ := s.queue.ListWorks(); len(works) != 0 {
		t.Error("the wait for the model took a turn")
	}
}

func TestARunWhoseModelIsNoLongerFoundKeepsItsRequest(t *testing.T) {
	s := newScene(t)
	s.shelf.useErr = ports.ErrModelMissing
	s.transcribe(t)
	if file := s.space.Folder.GetFile("requests.json"); !strings.Contains(file, heron) {
		t.Errorf("the requests are %q, want that of the heron", file)
	}
}

func TestAFailedRunIsNotResumedWhileItIsSettled(t *testing.T) {
	s := newScene(t)
	s.shelf.recognizer.OnPiece = func(int) error { return errDecoder }
	s.onReport = func() {
		if err := s.Resume(t.Context(), lectures); err != nil {
			t.Error(err)
		}
	}
	s.transcribe(t)
	s.runs.Close()
	if opened := s.shelf.recognizer.ListOpened(); len(opened) != 1 {
		t.Errorf("the recording was opened %d times, want 1", len(opened))
	}
	if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason == "" {
		t.Errorf("the tasks are %+v, want one that failed", tasks)
	}
}

func TestAFailedRecordingIsTranscribedAgainOnlyWhenAPersonAsks(t *testing.T) {
	s := newScene(t)
	s.shelf.recognizer.OnPiece = func(number int) error {
		if number == 6 {
			return errDecoder
		}
		return nil
	}
	s.transcribe(t)
	tasks := s.queue.ListTasks()
	if len(tasks) != 1 || tasks[0].FailureReason != "error.notTranscribed" {
		t.Fatalf("the tasks are %+v, want one that failed", tasks)
	}

	s.shelf.recognizer.OnPiece = nil
	if _, err := s.startAutomatic(t, heron, nil); err != nil {
		t.Fatal(err)
	}
	<-s.ended
	if opened := s.shelf.recognizer.ListOpened(); len(opened) != 1 {
		t.Errorf("the automatic run opened the failed recording again: %v", opened)
	}

	s.transcribe(t)
	// The recognizer counts from where the run went on.
	want := "second 1, second 2, second 3, second 4, second 1, second 2, second 3, second 4, second 5, second 6"
	if got := s.getText(s.getKey("ru")); got != want {
		t.Errorf("the run a person asked for wrote %q, want %q", got, want)
	}
}

func TestAnAutomaticRunTranscribesARecordingAfterTheHostStoredNoTranscript(t *testing.T) {
	s := newScene(t)
	s.space.Texts.SetError("PutVersion partial", errDecoder)
	s.transcribe(t)
	s.space.Texts.SetError("PutVersion partial", nil)

	if _, err := s.startAutomatic(t, heron, nil); err != nil {
		t.Fatal(err)
	}
	<-s.ended

	if got := s.getText(s.getKey("ru")); got != wholeText {
		t.Errorf("the automatic run wrote %q, want %q", got, wholeText)
	}
}

func TestCreateReportsWhatIsThereAndWaitsForTheModel(t *testing.T) {
	s := newScene(t)
	s.shelf.missing = true
	out, err := s.Create(t.Context(), lectures, heron)
	if err != nil || out.State != transcribe.StateStarted || out.TaskID == "" {
		t.Fatalf("Create = %+v, %v, want a run that waits for the model", out, err)
	}
	<-s.ended
	s.space.Texts.SetVersions(heron, "proofread", domain.TextVersion{PluginID: "org.example.other", Key: "abc", Kind: "transcript"})
	if out, err := s.Create(t.Context(), lectures, heron); err != nil || out.State != transcribe.StateDone || out.Version != "proofread" {
		t.Errorf("Create = %+v, %v, want the version that is read", out, err)
	}
	if _, err := s.Create(t.Context(), "", heron); err == nil {
		t.Error("a call that names no vault was taken")
	}
}

func TestASecondRequestForARunningRecordingIsRefused(t *testing.T) {
	s := newScene(t)
	release := s.queue.Hold()
	if err := s.Start(t.Context(), "", heron); err != nil {
		t.Fatal(err)
	}
	s.shelf.missing = true
	if err := s.Start(t.Context(), lectures, heron); !errors.Is(err, transcribe.ErrAlreadyTranscribing) || errors.Is(err, transcribe.ErrCannotStart) {
		t.Errorf("the second start returned %v", err)
	}
	if out, err := s.Create(t.Context(), lectures, heron); err != nil || out.State != transcribe.StateRunning {
		t.Errorf("Create = %+v, %v, want the state running", out, err)
	}
	release()
	<-s.ended
}

func TestARequestForAMissingFileEndsWithItsResume(t *testing.T) {
	s := newScene(t)
	s.space.Folder.SetFile("requests.json", `{"requests":[{"path":"birds/gone.wav","language":"ru"}]}`)
	if err := s.Resume(t.Context(), lectures); err != nil {
		t.Fatal(err)
	}
	<-s.ended
	if names := s.space.Folder.ListNames(); len(names) != 0 {
		t.Errorf("the folder keeps %v", names)
	}
}

func TestNoRunStartsAfterClose(t *testing.T) {
	s := newScene(t)
	s.runs.Close()
	if err := s.Start(t.Context(), "", heron); err == nil {
		t.Error("a run started after Close")
	}
}
