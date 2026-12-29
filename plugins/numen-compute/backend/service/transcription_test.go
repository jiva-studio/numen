package service

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/feedruns"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/hostfiles"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

const lectures domain.VaultID = "Lectures"

const (
	lecture      = "Lectures/spring-tide.mp3"
	lectureSound = "ID3 the bytes of a lecture on the tides"
	neapTide     = "Lectures/neap-tide.mp3"
	// workDeadline is how long a transcription may run before the test fails.
	workDeadline = time.Minute
)

// transcription is the transcription of the plugin over the Compute stand-in, the sign-in stand-in and the vault
// Lectures, which holds the lecture and is shown.
type transcription struct {
	world
	space       *testsupport.Space
	tasks       *testsupport.Tasks
	commands    *command.Registry
	transcriber *transcribe.Transcriber
	auto        *feed.Automatic
}

// reports are the failures of the background work the plugin reported, as "what: error".
type reports struct {
	mu   sync.Mutex
	list []string
}

func (r *reports) add(what string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = append(r.list, what+": "+err.Error())
}

func (r *reports) take() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.list)
}

func newTranscription(t *testing.T, tokens ...string) *transcription {
	t.Helper()
	return newTranscriptionInWorld(t, newWorld(t, tokens...))
}

func newTranscriptionInWorld(t *testing.T, w world) *transcription {
	t.Helper()
	space, tasks := testsupport.NewSpace(lectures), testsupport.NewTasks()
	space.Vault.SetFile(lecture, lectureSound)
	spaces := testsupport.NewSpaces(space)
	transcriber, auto := buildTranscription(w.built, w.settings.GetLanguage, hostClients{
		files:    hostfiles.New(func(id domain.VaultID) hostfiles.Vault { return spaces.Get(id).Vault }),
		getFeed:  func(id domain.VaultID) host.FileChangeLister { return spaces.Get(id).Feed },
		getStore: func(id domain.VaultID) changes.Store { return spaces.Get(id).Folder },
		getTexts: func(id domain.VaultID) host.TextVersions { return spaces.Get(id).Texts },
		tasks:    tasks,
		report:   func(string, error) {},
	})
	t.Cleanup(transcriber.Close)
	t.Cleanup(auto.Close)
	commands, err := newCommands(transcriber)
	if err != nil {
		t.Fatal(err)
	}
	return &transcription{world: w, space: space, tasks: tasks, commands: commands, transcriber: transcriber, auto: auto}
}

func (w *transcription) transcribe(t *testing.T, path string) {
	t.Helper()
	answer, err := w.commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: path})
	if err != nil || answer.Message != "command.transcribe" || answer.Params["path"] != path {
		t.Fatalf("the command answered %+v (%v)", answer, err)
	}
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.After(workDeadline)
	for !condition() {
		select {
		case <-deadline:
			t.Fatalf("after %v still not: %s", workDeadline, what)
		case <-time.After(time.Millisecond):
		}
	}
}

func (w *transcription) waitUntilNoRun(t *testing.T, path string) {
	t.Helper()
	waitUntil(t, "the transcription of "+path+" ended", func() bool { return !w.transcriber.IsRunning(lectures, path) })
}

func (w *transcription) holdRecordings(t *testing.T) (release func()) {
	t.Helper()
	released := make(chan struct{})
	gate := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fakecompute.ListenPath {
			select {
			case <-released:
			case <-r.Context().Done():
				return
			}
		}
		w.stand.ServeHTTP(rw, r)
	}))
	t.Cleanup(gate.Close)
	release = sync.OnceFunc(func() { close(released) })
	t.Cleanup(release)
	w.settings.Apply(map[string]string{hostsettings.SettingServer: gate.URL + "/", hostsettings.SettingSignInServer: w.signIn.URL})
	return release
}

func newTranscriptVersion(path, content string) domain.TextVersion {
	return domain.TextVersion{Path: path, PluginID: transcribe.PluginID, Key: domain.HashContent([]byte(content)), Kind: "transcript"}
}

func TestTheCommandSendsTheRecordingAsItIsAndWritesTheTranscriptOfTheServer(t *testing.T) {
	w := newTranscription(t, "session-1")

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	puts := w.space.Texts.ListPuts()
	if len(puts) != 1 || puts[0].Path != lecture || puts[0].Kind != "transcript" {
		t.Fatalf("the versions put are %+v, want one transcript of the lecture", puts)
	}
	want := []domain.TextSegment{
		{Text: "The spring tide comes twice a month.\n", Selector: `{"t":[0.24,2.5]}`},
		{Text: "The moon pulls the sea.\n", Selector: `{"t":[3.1,5.75]}`},
	}
	if !slices.Equal(puts[0].Segments, want) {
		t.Errorf("the transcript is %+v, want %+v", puts[0].Segments, want)
	}
	sent := w.stand.ListListenRequests()
	if len(sent) != 1 || string(sent[0].Body) != lectureSound || sent[0].ContentType != "audio/mpeg" {
		t.Fatalf("the server got %+v, want the bytes of the recording as they are", sent)
	}
	if query := sent[0].Query; query.Get("model") != "nova-3" || query.Get("language") != "en" || query.Get("utterances") != "true" {
		t.Errorf("the query is %v, want Nova-3 in English cut into utterances", query)
	}
	if tasks := w.tasks.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks %+v are listed after the transcript was written", tasks)
	}
}

func TestTheCommandReturnsTheErrorOfAStart(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.transcriber.Close()

	answer, err := w.commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: lecture})

	if failed, isFailed := errors.AsType[*command.FailedError](err); !isFailed || failed.Message != "error.closed" {
		t.Errorf("the command after the close answered %+v (%v), want error.closed", answer, err)
	}
}

func TestTheCommandNamesARecordingThatIsBeingTranscribed(t *testing.T) {
	w := newTranscription(t, "session-1")
	release := w.holdRecordings(t)
	defer release()
	w.transcribe(t, lecture)

	_, err := w.commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: lecture})

	failed, isFailed := errors.AsType[*command.FailedError](err)
	if !isFailed || failed.Message != "error.alreadyTranscribing" || failed.Params["path"] != lecture {
		t.Errorf("a second run answered %v, want error.alreadyTranscribing of %s", err, lecture)
	}
}

func TestATranscriptionGoesToTheServerTheSessionWasOpenedForWhenTheServerChangesDuringTheSignIn(t *testing.T) {
	changing, elsewhere, elsewhereURL := newWorldWhereTheServerChangesDuringTheSignIn(t)
	w := newTranscriptionInWorld(t, changing)

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if sent := elsewhere.ListListenRequests(); len(sent) != 0 {
		t.Errorf("the session opened for %s went to %s with %d recordings, want none", w.standURL, elsewhereURL, len(sent))
	}
	if sent := w.stand.ListListenRequests(); len(sent) != 1 || len(w.space.Texts.ListPuts()) != 1 {
		t.Errorf("the server the session was opened for got %d recordings, want one and its transcript", len(sent))
	}
}

func TestAReachedLimitIsShownAsTheFailureOfTheTaskAndWritesNoTranscript(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.stand.SetLimitCode(fakecompute.LimitReached)

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	tasks := w.tasks.ListTasks()
	if len(tasks) != 1 || tasks[0].FailureReason != "error.limitReached" {
		t.Fatalf("the tasks are %+v, want one failed on the limit", tasks)
	}
	if puts := w.space.Texts.ListPuts(); len(puts) != 0 {
		t.Errorf("the versions put are %+v, want none", puts)
	}
}

func getCursor(seq int64) host.FileChangeCursor {
	return host.FileChangeCursor{FeedID: "feed", Seq: seq}
}

func TestTheFeedTranscribesARecordingAgainThatChangedDuringItsRun(t *testing.T) {
	const secondEdition = "ID3 the bytes of the second edition"
	w := newTranscription(t, "session-1")
	w.space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{Next: getCursor(9), IsReset: true})
	w.space.Feed.SetPage(getCursor(0), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: lecture, Event: host.EventFileAdded, Seq: 1}}, Next: getCursor(9),
	})
	release := w.holdRecordings(t)
	w.auto.Update(t.Context(), true)
	waitUntil(t, "the recording is read", func() bool { return len(w.space.Vault.ListReads()) == 1 })

	w.space.Vault.SetFile(lecture, secondEdition)
	w.space.Feed.SetPage(getCursor(9), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: lecture, Event: host.EventFileChanged, Seq: 10}}, Next: getCursor(10),
	})
	if err := w.auto.HandleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
		t.Fatal(err)
	}
	for _, task := range w.tasks.ListTasks() {
		if task.IsUserStarted {
			t.Errorf("the task %+v is shown as started by a person", task)
		}
	}
	release()

	waitUntil(t, "both editions are transcribed", func() bool { return len(w.space.Texts.ListPuts()) == 2 })
	if last := w.space.Texts.ListPuts()[1]; last.InputHash != domain.HashContent([]byte(secondEdition)) {
		t.Errorf("the last version put is %+v, want that of the second edition", last)
	}
	if sent := w.stand.ListListenRequests(); len(sent) != 2 || string(sent[1].Body) != secondEdition {
		t.Errorf("the server got %d recordings, want each edition once", len(sent))
	}
}

func TestTheRunsOfTheFeedReportTheStateOfTheTranscriber(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.space.Vault.SetFile(neapTide, "ID3 the bytes of a lecture on the neap tide")
	runs := feedruns.New(w.transcriber)
	w.holdRecordings(t)

	if state, err := runs.Start(t.Context(), lectures, lecture, func() {}); err != nil || state != feed.StateStarted {
		t.Fatalf("the first start = %v, %v, want started", state, err)
	}
	if state, err := runs.Start(t.Context(), lectures, lecture, func() {}); err != nil || state != feed.StateRunning {
		t.Errorf("a start during the run = %v, %v, want running", state, err)
	}
	if isRunning, err := runs.IsRunning(t.Context(), lectures, lecture); err != nil || !isRunning {
		t.Errorf("IsRunning during the run = %v, %v, want true", isRunning, err)
	}
	retries := 0
	if _, err := runs.Start(t.Context(), lectures, neapTide, func() { retries++ }); err != nil {
		t.Fatal(err)
	}
	w.transcriber.Close()

	if retries != 1 {
		t.Errorf("retry was called %d times for the waiting recording the close canceled, want once", retries)
	}
	if _, err := runs.Start(t.Context(), lectures, lecture, func() {}); err == nil {
		t.Error("a start after the close succeeded")
	}
	if isRunning, err := runs.IsRunning(t.Context(), lectures, lecture); err != nil || isRunning {
		t.Errorf("IsRunning after the close = %v, %v, want false", isRunning, err)
	}
}

func TestTheRunsOfTheFeedStartNothingForALiveTranscript(t *testing.T) {
	w := newTranscription(t, "session-1")
	version := newTranscriptVersion(lecture, lectureSound)
	w.space.Texts.SetVersions(lecture, version.GetID(), version)

	state, err := feedruns.New(w.transcriber).Start(t.Context(), lectures, lecture, nil)

	if err != nil || state != feed.StateDone {
		t.Errorf("Start = %v, %v, want done", state, err)
	}
}

func (w *transcription) setLanguage(language string) {
	w.settings.Apply(map[string]string{
		hostsettings.SettingServer: w.standURL + "/", hostsettings.SettingSignInServer: w.signIn.URL, hostsettings.SettingSpeechLanguage: language,
	})
}

func TestARecordingIsSentWithTheLanguageOfTheSettings(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.setLanguage("ru")

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if sent := w.stand.ListListenRequests(); len(sent) != 1 || sent[0].Query.Get("language") != "ru" {
		t.Errorf("the server got %+v, want the recording in Russian", sent)
	}
}

func TestTheCommandCannotStartInALanguageTheServerDoesNotRecognize(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.setLanguage("tt")

	_, err := w.commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: lecture})

	if !errors.Is(err, command.ErrUnavailable) || w.transcriber.IsRunning(lectures, lecture) || len(w.tasks.ListTasks()) != 0 {
		t.Errorf("the command answered %v with the tasks %+v, want it unavailable and nothing started", err, w.tasks.ListTasks())
	}
}
