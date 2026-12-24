package service

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

func holdRecordings(t *testing.T, w *transcription) func() {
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
	release := sync.OnceFunc(func() { close(released) })
	t.Cleanup(release)
	w.settings.Apply(map[string]string{hostsettings.SettingServer: gate.URL + "/", hostsettings.SettingSignInServer: w.signIn.URL})
	return release
}

func listFailures(w *transcription) []string {
	var failures []string
	for _, task := range w.queue.ListTasks() {
		if task.FailureReason != "" {
			failures = append(failures, task.Detail+": "+task.FailureReason)
		}
	}
	return failures
}

func (w *transcription) runCommand(t *testing.T, path string) error {
	t.Helper()
	_, err := w.commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: path})
	return err
}

func TestATranscriptionAskedForAfterTheCloseIsRefused(t *testing.T) {
	w := newTranscription(t, "session-1")
	vault := w.vault.Vault().ID

	w.transcriber.Close()

	if err := w.runCommand(t, lecture); err == nil {
		t.Error("the command started a transcription after the close")
	}
	if _, err := w.transcriber.Create(t.Context(), vault, lecture); err == nil {
		t.Error("transcript_create started a transcription after the close")
	}
	if _, err := w.transcriber.StartInBackground(t.Context(), vault, lecture, nil); err == nil {
		t.Error("the feed started a transcription after the close")
	}
	if w.transcriber.IsRunning(vault, lecture) || len(w.queue.ListTasks()) != 0 || len(w.stand.ListListenRequests()) != 0 {
		t.Errorf("a transcription ran after the close; tasks %+v", w.queue.ListTasks())
	}
}

func TestARecordingIsNotStartedAgainWhileItIsTranscribed(t *testing.T) {
	const neapTide = "Lectures/neap-tide.mp3"
	w := newTranscription(t, "session-1")
	w.vault.WriteFile(neapTide, "ID3 the bytes of a lecture on the neap tide")
	vault := w.vault.Vault().ID
	release := holdRecordings(t, w)
	w.transcribe(t, lecture)

	err := w.runCommand(t, lecture)
	state, backgroundErr := w.transcriber.StartInBackground(t.Context(), vault, lecture, nil)
	other, otherErr := w.transcriber.StartInBackground(t.Context(), vault, neapTide, nil)

	if !errors.Is(err, transcribe.ErrAlreadyTranscribing) {
		t.Errorf("a second command answered %v, want %v", err, transcribe.ErrAlreadyTranscribing)
	}
	if tasks := w.queue.ListTasks(); len(tasks) != 2 || tasks[0].Detail != lecture || !tasks[0].IsUserStarted ||
		tasks[0].CompletedCount != 0 || tasks[0].TotalCount != 0 || tasks[0].Unit != host.UnitThings {
		t.Errorf("the tasks are %+v, want the lecture started by a person with no count of its progress", tasks)
	}
	if state != transcribe.StateRunning || backgroundErr != nil {
		t.Errorf("the feed found the state %v (%v), want running", state, backgroundErr)
	}
	if other != transcribe.StateStarted || otherErr != nil {
		t.Errorf("the feed started another recording with the state %v (%v), want started", other, otherErr)
	}
	release()
	w.waitUntilNoRun(t, lecture)
	w.waitUntilNoRun(t, neapTide)
	if done, err := w.transcriber.StartInBackground(t.Context(), vault, lecture, nil); done != transcribe.StateDone || err != nil {
		t.Errorf("the feed found the state %v (%v) for the transcribed recording, want done", done, err)
	}
	if sent := w.stand.ListListenRequests(); len(sent) != 2 {
		t.Errorf("the server got %d recordings, want one of each", len(sent))
	}
}

// refusedShownVault is the files of a host that cannot name the vault its window shows.
type refusedShownVault struct {
	transcribe.Files
	err error
}

func (f refusedShownVault) GetShownVaultID(context.Context) (domain.VaultID, error) {
	return "", f.err
}

func TestACommandFailsWhenTheHostCannotNameTheShownVault(t *testing.T) {
	closedWindow := errors.New("no window is open")
	w := newTranscriptionInWorld(t, newWorld(t, "session-1"), hostWraps{
		files: func(files transcribe.Files) transcribe.Files {
			return refusedShownVault{Files: files, err: closedWindow}
		},
		store: nil, texts: nil, tasks: nil,
	})

	err := w.runCommand(t, lecture)

	if !errors.Is(err, closedWindow) {
		t.Errorf("the command answered %v, want the failure of the host", err)
	}
	if len(w.queue.ListTasks()) != 0 {
		t.Errorf("the tasks are %+v, want none", w.queue.ListTasks())
	}
}

func TestCreateRefusesARequestWithoutAVaultAndAFileThatIsNoRecording(t *testing.T) {
	w := newTranscription(t, "session-1")

	_, noVaultErr := w.transcriber.Create(t.Context(), "", lecture)
	_, noteErr := w.transcriber.Create(t.Context(), w.vault.Vault().ID, "Lectures/tides.md")

	if noVaultErr == nil {
		t.Error("a request without a vault was accepted")
	}
	if noteErr == nil || !strings.Contains(noteErr.Error(), "Lectures/tides.md") {
		t.Errorf("a note was answered %v, want a refusal that names it", noteErr)
	}
	if len(w.queue.ListTasks()) != 0 {
		t.Errorf("the tasks are %+v, want none", w.queue.ListTasks())
	}
}

// refusedListing is the text versions of a host that cannot list them.
type refusedListing struct {
	host.TextVersions
	err error
}

func (r refusedListing) ListVersions(context.Context, string) (host.TextVersionList, error) {
	return host.TextVersionList{}, r.err
}

func TestNothingStartsWhenTheTextsOfTheRecordingCannotBeListed(t *testing.T) {
	busy := errors.New("the index is busy")
	w := newTranscriptionInWorld(t, newWorld(t, "session-1"), hostWraps{
		files: nil, store: nil, tasks: nil,
		texts: func(texts host.TextVersions) host.TextVersions { return refusedListing{TextVersions: texts, err: busy} },
	})
	vault := w.vault.Vault().ID

	_, createErr := w.transcriber.Create(t.Context(), vault, lecture)
	_, backgroundErr := w.transcriber.StartInBackground(t.Context(), vault, lecture, nil)

	if !errors.Is(createErr, busy) || !errors.Is(backgroundErr, busy) {
		t.Errorf("transcript_create answered %v and the feed %v, want the failure of the host", createErr, backgroundErr)
	}
	if len(w.queue.ListTasks()) != 0 || len(w.stand.ListListenRequests()) != 0 {
		t.Errorf("a transcription started; tasks %+v", w.queue.ListTasks())
	}
}

// refusedTasks is the list of tasks of a host that refuses to show a task, to show a failure or to finish a task.
type refusedTasks struct {
	transcribe.Tasks
	showErr, failureErr, finishErr error
}

func (r refusedTasks) ReportTask(ctx context.Context, task host.Task) error {
	if task.FailureReason == "" && r.showErr != nil {
		return r.showErr
	}
	if task.FailureReason != "" && r.failureErr != nil {
		return r.failureErr
	}
	return r.Tasks.ReportTask(ctx, task)
}

func (r refusedTasks) FinishTask(ctx context.Context, id string) error {
	if r.finishErr != nil {
		return r.finishErr
	}
	return r.Tasks.FinishTask(ctx, id)
}

func newTranscriptionOverTasks(t *testing.T, tasks refusedTasks) *transcription {
	t.Helper()
	return newTranscriptionInWorld(t, newWorld(t, "session-1"), hostWraps{
		files: nil, store: nil, texts: nil,
		tasks: func(queue transcribe.Tasks) transcribe.Tasks { tasks.Tasks = queue; return tasks },
	})
}

func TestATaskTheHostRefusesToShowStartsNoTranscription(t *testing.T) {
	full := errors.New("the list of tasks is full")
	w := newTranscriptionOverTasks(t, refusedTasks{Tasks: nil, showErr: full, failureErr: nil, finishErr: nil})

	err := w.runCommand(t, lecture)

	if !errors.Is(err, full) {
		t.Errorf("the command answered %v, want the failure of the host", err)
	}
	if w.transcriber.IsRunning(w.vault.Vault().ID, lecture) || len(w.stand.ListListenRequests()) != 0 {
		t.Error("the recording is transcribed without a task")
	}
	w.transcriber.Close()
}

func TestAFinishTheHostRefusesIsReported(t *testing.T) {
	gone := errors.New("the host went away")
	w := newTranscriptionOverTasks(t, refusedTasks{Tasks: nil, showErr: nil, failureErr: nil, finishErr: gone})

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if want := "finish the task of " + lecture + ": the host went away"; !slices.Equal(w.reports.take(), []string{want}) {
		t.Errorf("the reports are %q, want %q", w.reports.take(), want)
	}
}

func TestAFailureTheHostCannotShowIsReportedWithTheFailure(t *testing.T) {
	gone := errors.New("the host went away")
	w := newTranscriptionOverTasks(t, refusedTasks{Tasks: nil, showErr: nil, failureErr: gone, finishErr: nil})
	w.stand.SetTokenLimit(0)

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	got := w.reports.take()
	if len(got) != 2 || got[0] != "show the failure of "+lecture+": the host went away" ||
		!strings.HasPrefix(got[1], "transcribe "+lecture+": ") || !strings.Contains(got[1], "the monthly limit is reached") {
		t.Errorf("the reports are %q, want the failure the host did not show and the failure of the transcription", got)
	}
}

// deadlineTasks is the list of tasks of the host, recording the deadline of each report of a task.
type deadlineTasks struct {
	transcribe.Tasks
	mu        sync.Mutex
	deadlines []time.Time
}

func (d *deadlineTasks) record(ctx context.Context) {
	d.mu.Lock()
	defer d.mu.Unlock()
	deadline, _ := ctx.Deadline()
	d.deadlines = append(d.deadlines, deadline)
}

func (d *deadlineTasks) ReportTask(ctx context.Context, task host.Task) error {
	d.record(ctx)
	return d.Tasks.ReportTask(ctx, task)
}

func (d *deadlineTasks) FinishTask(ctx context.Context, id string) error {
	d.record(ctx)
	return d.Tasks.FinishTask(ctx, id)
}

func getDeadline(t *testing.T, span time.Duration) time.Time {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), span)
	defer cancel()
	deadline, _ := ctx.Deadline()
	return deadline
}

func TestTheHostHasTenSecondsForEachReportOfATask(t *testing.T) {
	tasks := &deadlineTasks{Tasks: nil, mu: sync.Mutex{}, deadlines: nil}
	w := newTranscriptionInWorld(t, newWorld(t, "session-1"), hostWraps{
		files: nil, store: nil, texts: nil,
		tasks: func(queue transcribe.Tasks) transcribe.Tasks { tasks.Tasks = queue; return tasks },
	})
	earliest := getDeadline(t, 9500*time.Millisecond)

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	latest := getDeadline(t, 10*time.Second)
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	if len(tasks.deadlines) != 2 {
		t.Fatalf("the host got %d reports, want the start and the finish", len(tasks.deadlines))
	}
	for _, deadline := range tasks.deadlines {
		if !deadline.After(earliest) || deadline.After(latest) {
			t.Errorf("a report must end by %v, want ten seconds after it starts, between %v and %v", deadline, earliest, latest)
		}
	}
}

func TestARecordingTheHostCannotReadFailsItsTask(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.vault.Refuse(lecture, errors.New("the file is locked"))

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if failures := listFailures(w); len(failures) != 1 || !strings.Contains(failures[0], "read "+lecture) || !strings.Contains(failures[0], "the file is locked") {
		t.Errorf("the failures are %q, want the read of the recording", failures)
	}
	if got := w.reports.take(); len(got) != 1 || !strings.HasPrefix(got[0], "transcribe "+lecture+": ") {
		t.Errorf("the reports are %q, want the failure of the transcription", got)
	}
	if sent := w.stand.ListListenRequests(); len(sent) != 0 {
		t.Errorf("the server got %d recordings, want none", len(sent))
	}
}

// heldReads is the files of a host that answers no read of a recording until the read is canceled.
type heldReads struct {
	transcribe.Files
	entered chan struct{}
}

func (h heldReads) ReadFile(ctx context.Context, _ domain.VaultID, _ string) ([]byte, error) {
	close(h.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestCloseEndsARunningTranscriptionWithoutAFailure(t *testing.T) {
	entered := make(chan struct{})
	w := newTranscriptionInWorld(t, newWorld(t, "session-1"), hostWraps{
		files: func(files transcribe.Files) transcribe.Files { return heldReads{Files: files, entered: entered} },
		store: nil, texts: nil, tasks: nil,
	})
	w.transcribe(t, lecture)
	<-entered

	w.transcriber.Close()

	if tasks := w.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks are %+v after the close, want none", tasks)
	}
	if got := w.reports.take(); len(got) != 0 {
		t.Errorf("the reports are %q, want none", got)
	}
}

// refusedLookup is the plugin's folder whose lookup of a transcript fails.
type refusedLookup struct {
	transcribe.Folder
}

func (r refusedLookup) Read(ctx context.Context, name string) ([]byte, error) {
	if strings.HasSuffix(name, ".jsonl") {
		return nil, errors.New("the store is unreadable")
	}
	return r.Folder.Read(ctx, name)
}

func TestATranscriptLookupTheStoreRefusesFailsTheTask(t *testing.T) {
	w := newTranscriptionOverStore(t, func(folder transcribe.Folder) transcribe.Folder {
		return refusedLookup{Folder: folder}
	}, "session-1")

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if failures := listFailures(w); len(failures) != 1 || !strings.Contains(failures[0], "the store is unreadable") {
		t.Errorf("the failures are %q, want the refused lookup", failures)
	}
	if sent := w.stand.ListListenRequests(); len(sent) != 0 {
		t.Errorf("the server got %d recordings, want none", len(sent))
	}
}

// refusedTranscriptWrite is the plugin's folder that cannot write a transcript.
type refusedTranscriptWrite struct {
	transcribe.Folder
}

func (r refusedTranscriptWrite) Write(ctx context.Context, name string, content []byte) error {
	if strings.HasSuffix(name, ".jsonl") {
		return errors.New("the disk is full")
	}
	return r.Folder.Write(ctx, name, content)
}

func TestATranscriptTheStoreCannotWriteFailsTheTask(t *testing.T) {
	w := newTranscriptionOverStore(t, func(folder transcribe.Folder) transcribe.Folder {
		return refusedTranscriptWrite{Folder: folder}
	}, "session-1")

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if failures := listFailures(w); len(failures) != 1 || !strings.Contains(failures[0], "the disk is full") {
		t.Errorf("the failures are %q, want the refused write", failures)
	}
	if version, _ := w.readLiveTranscript(t, lecture); version.Key != "" {
		t.Errorf("the live version is %+v, want none", version)
	}
}

func TestARecordingOfAFormatThePluginDoesNotListIsSentAsBytesOfUnknownType(t *testing.T) {
	const webm = "Lectures/spring-tide.weba"
	w := newTranscription(t, "session-1")
	w.vault.WriteFile(webm, lectureSound)
	w.texts.WriteFile(webm, []byte(lectureSound))

	w.transcribe(t, webm)
	w.waitUntilNoRun(t, webm)

	if sent := w.stand.ListListenRequests(); len(sent) != 1 || sent[0].ContentType != "application/octet-stream" {
		t.Errorf("the server got %+v, want the bytes as of unknown type", sent)
	}
}

func TestATranscriptionFailsWhenTheDeviceCannotSignIn(t *testing.T) {
	w := newTranscription(t, "session-1")
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	w.settings.Apply(map[string]string{hostsettings.SettingServer: w.standURL + "/", hostsettings.SettingSignInServer: gone.URL})

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if failures := listFailures(w); len(failures) != 1 {
		t.Errorf("the failures are %q, want the failed sign-in", failures)
	}
	if version, _ := w.readLiveTranscript(t, lecture); version.Key != "" || len(w.stand.ListListenRequests()) != 0 {
		t.Errorf("the live version is %+v, want none and no recording sent", version)
	}
}

// refusedChallenges is the transport to the servers that refuses every challenge of a sign-in once isRefused is set,
// and counts the refused ones.
type refusedChallenges struct {
	isRefused *atomic.Bool
	refused   *atomic.Int32
}

func (r refusedChallenges) RoundTrip(request *http.Request) (*http.Response, error) {
	if r.isRefused.Load() && strings.HasSuffix(request.URL.Path, accountv1connect.SignInServiceGetChallengeProcedure) {
		r.refused.Add(1)
		return nil, errors.New("the sign-in server is down")
	}
	return http.DefaultTransport.RoundTrip(request)
}

func TestASignInRefusedAfterTheServerEndedTheSessionFailsTheTaskWithoutASecondTry(t *testing.T) {
	transport := refusedChallenges{isRefused: &atomic.Bool{}, refused: &atomic.Int32{}}
	httpClient := newHTTPClient()
	httpClient.Transport = transport
	w := newTranscriptionInWorld(t, newWorldWithHTTPClient(t, httpClient, "session-1"), hostWraps{files: nil, store: nil, texts: nil, tasks: nil})
	if _, err := w.built.sessions.GetAccess(t.Context()); err != nil {
		t.Fatal(err)
	}
	transport.isRefused.Store(true)
	w.stand.SetToken("session-2")

	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)

	if failures := listFailures(w); len(failures) != 1 {
		t.Errorf("the failures are %q, want the refused sign-in", failures)
	}
	if refused := transport.refused.Load(); refused != 1 {
		t.Errorf("the plugin asked %d times to sign in again, want once", refused)
	}
}

// stuckTranscriptWrite is the plugin's folder whose write of a transcript waits for release, even past a cancel.
type stuckTranscriptWrite struct {
	transcribe.Folder
	entered chan struct{}
	release chan struct{}
}

func (s stuckTranscriptWrite) Write(ctx context.Context, name string, content []byte) error {
	if strings.HasSuffix(name, ".jsonl") {
		close(s.entered)
		<-s.release
	}
	return s.Folder.Write(ctx, name, content)
}

func newTranscriptionWithBlockedWrite(t *testing.T) (*transcription, func()) {
	t.Helper()
	entered, release := make(chan struct{}), make(chan struct{})
	w := newTranscriptionOverStore(t, func(folder transcribe.Folder) transcribe.Folder {
		return stuckTranscriptWrite{Folder: folder, entered: entered, release: release}
	}, "session-1")
	unblock := sync.OnceFunc(func() { close(release) })
	t.Cleanup(unblock)
	w.transcribe(t, lecture)
	<-entered
	return w, unblock
}

func TestCloseEndsARunWaitingForAnotherRunOfTheSameBytes(t *testing.T) {
	const lectureCopy = "Lectures/spring-tide (copy).mp3"
	w, release := newTranscriptionWithBlockedWrite(t)
	w.vault.WriteFile(lectureCopy, lectureSound)
	w.texts.WriteFile(lectureCopy, []byte(lectureSound))
	w.transcribe(t, lectureCopy)

	closed := make(chan struct{})
	go func() {
		w.transcriber.Close()
		close(closed)
	}()
	w.waitUntilNoRun(t, lectureCopy)
	release()
	<-closed

	if failures := listFailures(w); len(failures) != 0 {
		t.Errorf("the failures are %q, want none", failures)
	}
	if sent := w.stand.ListListenRequests(); len(sent) != 1 {
		t.Errorf("the server got %d recordings, want one", len(sent))
	}
}

// refusedWhenSet is the text versions of a host that cannot list them while isRefused is set.
type refusedWhenSet struct {
	host.TextVersions
	isRefused *atomic.Bool
}

func (r refusedWhenSet) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	if r.isRefused.Load() {
		return host.TextVersionList{}, errors.New("the index is busy")
	}
	return r.TextVersions.ListVersions(ctx, path)
}

func newRecordingFollower(w *transcription) *feed.Follower {
	return feed.New(func(id domain.VaultID) feed.Vault {
		return feed.Vault{Feed: w.vault.With(id), Store: w.vault.Store().With(id), Pending: pendingjson.Codec{}}
	}, transcriptionRuns{transcriber: w.transcriber}, w.reports.add)
}

func TestAFeedUpdateAfterCloseKeepsTheWaitingRecordingPending(t *testing.T) {
	const next = "Lectures/neap-tide.mp3"
	w := newTranscription(t, "session-1")
	vault := w.vault.Vault().ID
	w.vault.WriteFile(next, "ID3 the bytes of a lecture on the neap tide")
	follower := newRecordingFollower(w)
	holdRecordings(t, w)
	w.transcribe(t, lecture)
	if err := follower.Execute(t.Context(), vault); err != nil {
		t.Fatal(err)
	}
	if !w.transcriber.IsRunning(vault, next) {
		t.Fatal("the second recording is missing from the queue")
	}

	w.transcriber.Close()
	if err := follower.Execute(t.Context(), vault); err != nil {
		t.Fatal(err)
	}
	content, err := w.vault.Store().Read(t.Context(), feed.PendingFile)
	if err != nil {
		t.Fatal(err)
	}
	files, ok := (pendingjson.Codec{}).ParseFiles(content)
	if !ok || !slices.Contains(slices.Collect(maps.Values(files)), next) {
		t.Errorf("pending files = %v, want the waiting recording %s", files, next)
	}
}

func TestTheFeedRetriesARecordingWhoseVersionCheckFailedAfterWaiting(t *testing.T) {
	const next = "Lectures/neap-tide.mp3"
	isRefused := &atomic.Bool{}
	w := newTranscriptionInWorld(t, newWorld(t, "session-1"), hostWraps{
		files: nil, store: nil, tasks: nil,
		texts: func(texts host.TextVersions) host.TextVersions {
			return refusedWhenSet{TextVersions: texts, isRefused: isRefused}
		},
	})
	vault := w.vault.Vault().ID
	w.vault.WriteFile(next, "ID3 the bytes of a lecture on the neap tide")
	w.texts.WriteFile(next, []byte("ID3 the bytes of a lecture on the neap tide"))
	follower := newRecordingFollower(w)
	release := holdRecordings(t, w)
	w.transcribe(t, lecture)
	if err := follower.Execute(t.Context(), vault); err != nil {
		t.Fatal(err)
	}
	if !w.transcriber.IsRunning(vault, next) {
		t.Fatal("the second recording is missing from the queue")
	}
	isRefused.Store(true)
	release()
	w.waitUntilNoRun(t, next)
	if failures := listFailures(w); !slices.Equal(failures, []string{next + ": the index is busy"}) {
		t.Fatalf("failures = %q, want the failed version check", failures)
	}

	isRefused.Store(false)
	if err := follower.Execute(t.Context(), vault); err != nil {
		t.Fatal(err)
	}
	w.waitUntilNoRun(t, next)
	if sent := w.stand.ListListenRequests(); len(sent) != 2 {
		t.Errorf("the server got %d recordings, want both lectures once", len(sent))
	}
	if version, _ := w.readLiveTranscript(t, next); version.PluginID != transcribe.PluginID {
		t.Errorf("the live version is %+v, want the transcript of the second lecture", version)
	}
}

func TestAStartOfARecordingThatIsBeingTranscribedAnswersRunningWithoutListingItsTexts(t *testing.T) {
	isRefused := &atomic.Bool{}
	w := newTranscriptionInWorld(t, newWorld(t, "session-1"), hostWraps{
		files: nil, store: nil, tasks: nil,
		texts: func(texts host.TextVersions) host.TextVersions {
			return refusedWhenSet{TextVersions: texts, isRefused: isRefused}
		},
	})
	vault := w.vault.Vault().ID
	release := holdRecordings(t, w)
	w.transcribe(t, lecture)
	isRefused.Store(true)

	state, backgroundErr := w.transcriber.StartInBackground(t.Context(), vault, lecture, nil)
	outcome, createErr := w.transcriber.Create(t.Context(), vault, lecture)

	if state != transcribe.StateRunning || backgroundErr != nil {
		t.Errorf("the feed found the state %v (%v), want running", state, backgroundErr)
	}
	if outcome.State != transcribe.StateRunning || createErr != nil {
		t.Errorf("transcript_create answered %+v (%v), want running", outcome, createErr)
	}
	isRefused.Store(false)
	release()
	w.waitUntilNoRun(t, lecture)
}

// startOnList is the text versions of a host whose first listing lets another start happen before it answers.
type startOnList struct {
	host.TextVersions
	once  *sync.Once
	start *func()
}

func (s startOnList) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	s.once.Do(*s.start)
	return s.TextVersions.ListVersions(ctx, path)
}

func TestABackgroundStartThatAPersonOvertakesAnswersRunning(t *testing.T) {
	start := func() {}
	w := newTranscriptionInWorld(t, newWorld(t, "session-1"), hostWraps{
		files: nil, store: nil, tasks: nil,
		texts: func(texts host.TextVersions) host.TextVersions {
			return startOnList{TextVersions: texts, once: &sync.Once{}, start: &start}
		},
	})
	release := holdRecordings(t, w)
	start = func() { w.transcribe(t, lecture) }

	state, err := w.transcriber.StartInBackground(t.Context(), w.vault.Vault().ID, lecture, nil)

	if state != transcribe.StateRunning || err != nil {
		t.Errorf("the feed found the state %v (%v), want the run the person started", state, err)
	}
	release()
	w.waitUntilNoRun(t, lecture)
	if sent := w.stand.ListListenRequests(); len(sent) != 1 {
		t.Errorf("the server got %d recordings, want one", len(sent))
	}
}
