package service

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/hostfiles"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

const (
	lecture      = "Lectures/spring-tide.mp3"
	lectureSound = "ID3 the bytes of a lecture on the tides"
	// workDeadline is how long a transcription may run before the test fails.
	workDeadline = time.Minute
)

// transcription is the transcription of the plugin over the Compute stand-in, the sign-in stand-in and the vault
// Lectures of the test host.
type transcription struct {
	world
	vault       *hosttest.Vault
	texts       *hosttest.Texts
	queue       *hosttest.Queue
	commands    *command.Registry
	transcriber *transcribe.Transcriber
	auto        *feed.Automatic
	reports     *reports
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

// hostWraps change what a part of the test host does; a nil wrap leaves the part as it is.
type hostWraps struct {
	files func(transcribe.Files) transcribe.Files
	store func(transcribe.Folder) transcribe.Folder
	texts func(host.TextVersions) host.TextVersions
	tasks func(transcribe.Tasks) transcribe.Tasks
}

func wrapPart[T any](wrap func(T) T, part T) T {
	if wrap == nil {
		return part
	}
	return wrap(part)
}

func newTranscription(t *testing.T, tokens ...string) *transcription {
	t.Helper()
	return newTranscriptionOverStore(t, func(folder transcribe.Folder) transcribe.Folder { return folder }, tokens...)
}

func newTranscriptionOverStore(t *testing.T, wrap func(transcribe.Folder) transcribe.Folder, tokens ...string) *transcription {
	t.Helper()
	return newTranscriptionInWorld(t, newWorld(t, tokens...), hostWraps{files: nil, store: wrap, texts: nil, tasks: nil})
}

func newTranscriptionInWorld(t *testing.T, w world, wraps hostWraps) *transcription {
	t.Helper()
	vault := hosttest.New("Lectures")
	vault.WriteFile(lecture, lectureSound)
	store := vault.Store()
	texts := hosttest.NewTexts(vault.Vault().ID, transcribe.PluginID)
	texts.WriteFile(lecture, []byte(lectureSound))
	texts.SetStore(transcribe.PluginID, store)
	queue := hosttest.NewQueue()
	reported := &reports{mu: sync.Mutex{}, list: nil}
	files := hostfiles.New(func(id domain.VaultID) hostfiles.Vault { return vault.With(id) })
	transcriber, auto := buildTranscription(w.built.sessions, w.built.speech, hostClients{
		files:   wrapPart(wraps.files, transcribe.Files(files)),
		getFeed: func(id domain.VaultID) host.FileChangeLister { return vault.With(id) },
		getStore: func(id domain.VaultID) transcribe.Folder {
			return wrapPart(wraps.store, transcribe.Folder(store.With(id)))
		},
		getTexts: func(id domain.VaultID) host.TextVersions {
			return wrapPart(wraps.texts, host.TextVersions(texts.With(id)))
		},
		tasks:  wrapPart(wraps.tasks, transcribe.Tasks(queue)),
		report: reported.add,
	})
	t.Cleanup(transcriber.Close)
	t.Cleanup(auto.Close)
	commands, err := newCommands(transcriber)
	if err != nil {
		t.Fatal(err)
	}
	return &transcription{
		world: w, vault: vault, texts: texts, queue: queue, commands: commands, transcriber: transcriber, auto: auto,
		reports: reported,
	}
}

func (w *transcription) transcribe(t *testing.T, path string) {
	t.Helper()
	answer, err := w.commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: path})
	if err != nil || answer.Message != "transcribing "+path {
		t.Fatalf("the command answered %+v (%v)", answer, err)
	}
}

func (w *transcription) waitUntilNoRun(t *testing.T, path string) {
	t.Helper()
	deadline := time.After(workDeadline)
	for w.transcriber.IsRunning(w.vault.Vault().ID, path) {
		select {
		case <-deadline:
			t.Fatalf("the transcription of %s did not end within %v; tasks %+v", path, workDeadline, w.queue.ListTasks())
		case <-time.After(time.Millisecond):
		}
	}
}

func (w *transcription) waitUntilTranscribed(t *testing.T, path string) {
	t.Helper()
	deadline := time.After(workDeadline)
	for {
		listing, err := w.texts.ListVersions(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if listing.Live != "" {
			return
		}
		select {
		case <-deadline:
			t.Fatalf("the recording has no transcript of its bytes within %v; versions %+v", workDeadline, listing.Versions)
		case <-time.After(time.Millisecond):
		}
	}
}

func (w *transcription) readLiveTranscript(t *testing.T, path string) (domain.TextVersion, string) {
	t.Helper()
	listing, err := w.texts.ListVersions(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range listing.Versions {
		if version.GetID() != listing.Live {
			continue
		}
		text, err := host.ReadWholeText(t.Context(), w.texts, version)
		if err != nil {
			t.Fatal(err)
		}
		var words []string
		for _, segment := range text.GetSegments() {
			words = append(words, strings.TrimSpace(segment.Text)+" "+string(segment.Selector))
		}
		return version, strings.Join(words, "\n")
	}
	return domain.TextVersion{}, ""
}

func TestTranscribeSendsTheRecordingAsItIsAndWritesWhatTheServerHeardAsTheLiveTranscript(t *testing.T) {
	w := newTranscription(t, "session-1")

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	version, text := w.readLiveTranscript(t, lecture)
	if version.Kind != "transcript" || version.PluginID != transcribe.PluginID {
		t.Fatalf("the live version is %+v, want a transcript of Numen Compute", version)
	}
	if want := "The spring tide comes twice a month. {\"t\":[0.24,2.5]}\nThe moon pulls the sea. {\"t\":[3.1,5.75]}"; text != want {
		t.Errorf("the transcript reads\n%s\nwant\n%s", text, want)
	}
	sent := w.stand.ListListenRequests()
	if len(sent) != 1 || string(sent[0].Body) != lectureSound || sent[0].ContentType != "audio/mpeg" {
		t.Fatalf("the server got %+v, want the bytes of the recording as they are", sent)
	}
	if query := sent[0].Query; query.Get("model") != "nova-3" || query.Get("language") != "multi" || query.Get("utterances") != "true" {
		t.Errorf("the query is %v, want Nova-3 in many languages cut into utterances", query)
	}
	if tasks := w.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks %+v are listed after the transcript was written", tasks)
	}
}

func TestATranscriptionGoesToTheServerTheSessionWasOpenedForWhenTheServerChangesDuringTheSignIn(t *testing.T) {
	changing, elsewhere, elsewhereURL := newWorldWhereTheServerChangesDuringTheSignIn(t)
	w := newTranscriptionInWorld(t, changing, hostWraps{files: nil, store: nil, texts: nil, tasks: nil})

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if sent := elsewhere.ListListenRequests(); len(sent) != 0 {
		t.Errorf("the session opened for %s went to %s with %d recordings, want none", w.standURL, elsewhereURL, len(sent))
	}
	if version, _ := w.readLiveTranscript(t, lecture); version.PluginID != transcribe.PluginID || len(w.stand.ListListenRequests()) != 1 {
		t.Errorf("the live version is %+v after %d recordings sent to the server the session was opened for, want the transcript of one",
			version, len(w.stand.ListListenRequests()))
	}
}

func TestTheSameBytesAreNotSentTwice(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if sent := w.stand.ListListenRequests(); len(sent) != 1 {
		t.Errorf("the server got %d recordings, want one", len(sent))
	}
	if version, _ := w.readLiveTranscript(t, lecture); version.PluginID != transcribe.PluginID {
		t.Errorf("the live version is %+v, want the transcript kept", version)
	}
}

func TestTwoRecordingsWithTheSameBytesStartedTogetherAreSentOnce(t *testing.T) {
	const lectureCopy = "Lectures/spring-tide (copy).mp3"
	w, release := newTranscriptionWithBlockedWrite(t)
	w.vault.WriteFile(lectureCopy, lectureSound)
	w.texts.WriteFile(lectureCopy, []byte(lectureSound))

	w.transcribe(t, lectureCopy)
	release()
	w.waitUntilNoRun(t, lecture)
	w.waitUntilNoRun(t, lectureCopy)

	if sent := w.stand.ListListenRequests(); len(sent) != 1 {
		t.Errorf("the server got %d recordings, want one", len(sent))
	}
	for _, path := range []string{lecture, lectureCopy} {
		if version, _ := w.readLiveTranscript(t, path); version.PluginID != transcribe.PluginID {
			t.Errorf("the live version of %s is %+v, want the transcript of Numen Compute", path, version)
		}
	}
}

func TestAReachedLimitIsShownAsTheFailureOfTheTaskAndWritesNoTranscript(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.stand.SetTokenLimit(0)

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	tasks := w.queue.ListTasks()
	if len(tasks) != 1 || !strings.Contains(tasks[0].FailureReason, "the monthly limit is reached until 2027-01-01") {
		t.Fatalf("the tasks are %+v, want one failed on the limit", tasks)
	}
	if version, _ := w.readLiveTranscript(t, lecture); version.Key != "" {
		t.Errorf("the live version is %+v, want none", version)
	}
}

func TestTheTranscriptionSignsInAgainWhenTheServerEndedTheSession(t *testing.T) {
	w := newTranscription(t, "session-1", "session-2")
	if _, err := w.built.sessions.GetAccess(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.stand.SetToken("session-2")

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	version, text := w.readLiveTranscript(t, lecture)
	if version.PluginID != transcribe.PluginID || w.signIn.CountSignIns() != 2 {
		t.Errorf("the live version is %+v after %d sign-ins, want the transcript after a second sign-in", version, w.signIn.CountSignIns())
	}
	if !strings.HasPrefix(text, "The spring tide comes twice a month.") {
		t.Errorf("the transcript reads %q, want what the server heard", text)
	}
}

func TestAFilesChangedEventTranscribesTheRecordingsOfTheFeedInTheBackgroundWhileTheSettingIsOn(t *testing.T) {
	w := newTranscription(t, "session-1")
	event := "onFilesChanged:" + string(w.vault.Vault().ID)

	if err := w.auto.HandleEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	if sent := w.stand.ListListenRequests(); len(sent) != 0 {
		t.Fatalf("the setting off sent %d recordings, want none", len(sent))
	}
	w.auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	if err := w.auto.HandleEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	w.waitUntilNoRun(t, lecture)

	if version, _ := w.readLiveTranscript(t, lecture); version.PluginID != transcribe.PluginID {
		t.Errorf("the live version is %+v, want the transcript of Numen Compute", version)
	}
	if sent := w.stand.ListListenRequests(); len(sent) != 1 {
		t.Errorf("the server got %d recordings, want one", len(sent))
	}
}

// signaledReads is the files of a host that closes read after the first read of a recording.
type signaledReads struct {
	transcribe.Files
	once *sync.Once
	read chan struct{}
}

func (s signaledReads) ReadFile(ctx context.Context, vault domain.VaultID, path string) ([]byte, error) {
	defer s.once.Do(func() { close(s.read) })
	return s.Files.ReadFile(ctx, vault, path)
}

func TestARecordingChangedDuringItsRunIsTranscribedAgainWhenTheRunEnds(t *testing.T) {
	const secondEdition = "ID3 the bytes of the second edition"
	read := make(chan struct{})
	w := newTranscriptionInWorld(t, newWorld(t, "session-1"), hostWraps{
		files: func(files transcribe.Files) transcribe.Files {
			return signaledReads{Files: files, once: &sync.Once{}, read: read}
		},
		store: nil, texts: nil, tasks: nil,
	})
	event := "onFilesChanged:" + string(w.vault.Vault().ID)
	release := holdRecordings(t, w)
	w.auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	if err := w.auto.HandleEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	select {
	case <-read:
	case <-time.After(workDeadline):
		t.Fatal("the recording was not read")
	}

	w.vault.WriteFile(lecture, secondEdition)
	w.texts.WriteFile(lecture, []byte(secondEdition))
	if err := w.auto.HandleEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
	release()

	w.waitUntilTranscribed(t, lecture)
	if sent := w.stand.ListListenRequests(); len(sent) != 2 || string(sent[1].Body) != secondEdition {
		t.Errorf("the server got %d recordings, want each edition once", len(sent))
	}
}
