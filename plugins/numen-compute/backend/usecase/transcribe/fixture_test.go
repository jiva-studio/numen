package transcribe_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/hostfiles"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

const (
	lectures domain.VaultID = "Lectures"
	concerts domain.VaultID = "Concerts"
)

const (
	lecture      = "Lectures/spring-tide.mp3"
	lectureSound = "ID3 the bytes of a lecture on the tides"
	neapTide     = "Lectures/neap-tide.mp3"
	// workDeadline is how long a transcription may run before the test fails.
	workDeadline = time.Minute
)

// accessAnswer is one answer of the sessions of this device.
type accessAnswer struct {
	access session.Access
	err    error
}

func newAccess(token string) accessAnswer {
	return accessAnswer{access: session.Access{Token: token, Addresses: session.Addresses{Server: "https://compute.example.org", SignInServer: ""}}, err: nil}
}

// scriptedSessions are the sessions of this device, answering each GetAccess with the next answer and the last one
// from then on. refreshed is the tokens given to Refresh.
type scriptedSessions struct {
	mu         sync.Mutex
	answers    []accessAnswer
	refreshErr error
	refreshed  []string
}

func (s *scriptedSessions) GetAccess(ctx context.Context) (session.Access, error) {
	if err := ctx.Err(); err != nil {
		return session.Access{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.answers[0]
	if len(s.answers) > 1 {
		s.answers = s.answers[1:]
	}
	return next.access, next.err
}

func (s *scriptedSessions) Refresh(ctx context.Context, failed string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshed = append(s.refreshed, failed)
	return s.refreshErr
}

// request is a recording sent to the server.
type request struct {
	address, token, content, contentType string
}

// recordingServer records each request and answers it with the next error, and with one cue once there is none left.
// While held is set an answer waits until it is closed.
type recordingServer struct {
	mu       sync.Mutex
	answers  []error
	requests []request
	held     chan struct{}
}

func (s *recordingServer) hold() (release func()) {
	s.held = make(chan struct{})
	return sync.OnceFunc(func() { close(s.held) })
}

func (s *recordingServer) TranscribeRecording(ctx context.Context, address, token string, rec transcript.Recording) ([]transcript.Cue, error) {
	s.mu.Lock()
	s.requests = append(s.requests, request{address: address, token: token, content: string(rec.Content), contentType: rec.ContentType})
	var err error
	if len(s.answers) > 0 {
		err, s.answers = s.answers[0], s.answers[1:]
	}
	s.mu.Unlock()
	if s.held != nil {
		select {
		case <-s.held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, err
	}
	return []transcript.Cue{{Text: " The spring tide comes twice a month. ", From: 240, To: 2500}, {Text: " ", From: 2500, To: 3100}}, ctx.Err()
}

func (s *recordingServer) listRequests() []request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

func (s *recordingServer) listContents() []string {
	var contents []string
	for _, one := range s.listRequests() {
		contents = append(contents, one.content)
	}
	return contents
}

// plainSelectors is the format of the plugin with a span as its two milliseconds.
type plainSelectors struct{ transcriptjson.Codec }

func (plainSelectors) EncodeSelector(from, to int) (domain.Selector, error) {
	return domain.Selector(fmt.Sprintf("[%d,%d]", from, to)), nil
}

// listedPaths is the text versions of a vault, keeping the path of each listing. onList runs before a listing.
type listedPaths struct {
	*testsupport.Texts
	mu     sync.Mutex
	paths  []string
	onList func()
}

func (v *listedPaths) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	v.mu.Lock()
	v.paths = append(v.paths, path)
	onList := v.onList
	v.onList = nil
	v.mu.Unlock()
	if onList != nil {
		onList()
	}
	return v.Texts.ListVersions(ctx, path)
}

func (v *listedPaths) listPaths() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.paths)
}

// scene is the transcriber over the vault Lectures, which holds the lecture and is shown, and the empty vault Concerts.
type scene struct {
	space       *testsupport.Space
	concerts    *testsupport.Space
	texts       *listedPaths
	tasks       *testsupport.Tasks
	sessions    *scriptedSessions
	server      *recordingServer
	deps        transcribe.Deps
	language    string
	transcriber *transcribe.Transcriber
	mu          sync.Mutex
	reported    []string
	ended       []string
}

func newScene(t *testing.T) *scene {
	t.Helper()
	return newSceneOf(t, plainSelectors{})
}

func newSceneOf(t *testing.T, format transcribe.TextFormat) *scene {
	t.Helper()
	space := testsupport.NewSpace(lectures)
	space.Vault.SetFile(lecture, lectureSound)
	space.Vault.SetFile(neapTide, "ID3 the bytes of a lecture on the neap tide")
	s := &scene{
		space: space, concerts: testsupport.NewSpace(concerts), texts: &listedPaths{Texts: space.Texts}, tasks: testsupport.NewTasks(),
		sessions: &scriptedSessions{answers: []accessAnswer{newAccess("session-1")}}, server: &recordingServer{}, language: "en",
	}
	spaces := testsupport.NewSpaces(space, s.concerts)
	s.deps = transcribe.Deps{
		Host: transcribe.Host{
			Files: hostfiles.New(func(id domain.VaultID) hostfiles.Vault { return spaces.Get(id).Vault }),
			GetVault: func(id domain.VaultID) transcribe.Vault {
				if vault := spaces.Get(id); vault != space {
					return transcribe.Vault{Texts: vault.Texts, Folder: vault.Folder, Format: format}
				}
				return transcribe.Vault{Texts: s.texts, Folder: space.Folder, Format: format}
			},
			Tasks: s.tasks, NotifyRunEnd: s.recordRunEnd,
		},
		GetSessions: func(bool) ports.AccessSessions { return s.sessions }, Server: s.server, GetLanguage: func() string { return s.language }, Report: s.report,
	}
	s.restart(t)
	return s
}

func (s *scene) restart(t *testing.T) {
	t.Helper()
	if s.transcriber != nil {
		s.transcriber.Close()
	}
	s.transcriber = transcribe.New(s.deps)
	t.Cleanup(s.transcriber.Close)
}

func (s *scene) recordRunEnd(_ context.Context, vault domain.VaultID, path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ended = append(s.ended, string(vault)+" "+path)
}

func (s *scene) report(what string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reported = append(s.reported, what+": "+err.Error())
}

func (s *scene) start(t *testing.T, path string) {
	t.Helper()
	if err := s.transcriber.Start(t.Context(), lectures, path); err != nil {
		t.Fatal(err)
	}
}

func (s *scene) startInBackground(t *testing.T, path string, retry func()) {
	t.Helper()
	if state, err := s.transcriber.StartInBackground(t.Context(), lectures, path, retry); err != nil || state != transcribe.StateStarted {
		t.Fatalf("start %s: state %v, error %v", path, state, err)
	}
}

func (s *scene) waitUntilNoRun(t *testing.T, path string) {
	t.Helper()
	s.waitUntilNoRunIn(t, lectures, path)
}

func (s *scene) waitUntilNoRunIn(t *testing.T, vault domain.VaultID, path string) {
	t.Helper()
	deadline := time.After(workDeadline)
	for s.transcriber.IsRunning(vault, path) {
		select {
		case <-deadline:
			t.Fatalf("the transcription of %s did not end within %v; tasks %+v", path, workDeadline, s.tasks.ListTasks())
		case <-time.After(time.Millisecond):
		}
	}
}

func (s *scene) transcribe(t *testing.T, path string) {
	t.Helper()
	s.start(t, path)
	s.waitUntilNoRun(t, path)
}

func (s *scene) checkReports(t *testing.T, want ...string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Equal(s.reported, want) {
		t.Errorf("reported %q, want %q", s.reported, want)
	}
}

func (s *scene) checkFailure(t *testing.T, path, want string) {
	t.Helper()
	tasks := s.tasks.ListTasks()
	if len(tasks) != 1 || tasks[0].Detail != path || tasks[0].FailureReason != want {
		t.Errorf("the tasks are %+v, want that of %s failed with %q", tasks, path, want)
	}
}

func (s *scene) checkNoTask(t *testing.T) {
	t.Helper()
	if tasks := s.tasks.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks are %+v, want none", tasks)
	}
}

func (s *scene) checkSent(t *testing.T, want ...string) {
	t.Helper()
	if got := s.server.listContents(); !slices.Equal(got, want) {
		t.Errorf("the server got %q, want %q", got, want)
	}
}

func (s *scene) checkPutPaths(t *testing.T, want ...string) {
	t.Helper()
	var paths []string
	for _, put := range s.space.Texts.ListPuts() {
		paths = append(paths, put.Path)
	}
	if !slices.Equal(paths, want) {
		t.Errorf("versions were put for %q, want %q", paths, want)
	}
}

func (s *scene) checkNoAnswer(t *testing.T) {
	t.Helper()
	if names := s.space.Folder.ListNames(); len(names) != 0 {
		t.Errorf("the folder of the plugin holds %q, want no answer", names)
	}
}

func getTranscriptKey(content string) string { return domain.HashContent([]byte(content)) + "-en" }

func getAnswerName() string { return getTranscriptKey(lectureSound) + ".answer.json" }

func newTranscriptVersion(path, content string) domain.TextVersion {
	return domain.TextVersion{Path: path, PluginID: transcribe.PluginID, Key: getTranscriptKey(content), Kind: "transcript"}
}

func checkErrorText(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("the error is %v, want one that names %s", err, want)
	}
}

var errHost = errors.New("the host went away")
