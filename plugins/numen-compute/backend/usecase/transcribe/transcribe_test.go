package transcribe_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

const lecture = "Lectures/spring-tide.mp3"

// accessAnswer is one answer of the sessions of this device.
type accessAnswer struct {
	access session.Access
	err    error
}

// scriptedSessions are the sessions of this device, answering each GetAccess with the next answer.
type scriptedSessions struct {
	mu      sync.Mutex
	answers []accessAnswer
}

func (s *scriptedSessions) GetAccess(context.Context) (session.Access, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.answers[0]
	if len(s.answers) > 1 {
		s.answers = s.answers[1:]
	}
	return next.access, next.err
}

func (s *scriptedSessions) Refresh(context.Context, string) error { return nil }

// recordingServer records each request and waits for firstResponse before answering the first one if set.
type recordingServer struct {
	mu            sync.Mutex
	answers       []error
	requests      []string
	firstResponse chan struct{}
}

func (s *recordingServer) TranscribeRecording(ctx context.Context, _ string, _ string, rec transcript.Recording) ([]transcript.Cue, error) {
	s.mu.Lock()
	s.requests = append(s.requests, string(rec.Content))
	isFirst := len(s.requests) == 1
	var err error
	if len(s.answers) > 0 {
		err, s.answers = s.answers[0], s.answers[1:]
	}
	s.mu.Unlock()
	if isFirst && s.firstResponse != nil {
		select {
		case <-s.firstResponse:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return []transcript.Cue{{Text: "The spring tide comes twice a month.", From: 240, To: 2500}}, err
}

func (s *recordingServer) countRecordings() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

// refusedSelectors is a format of selectors that cannot encode a span.
type refusedSelectors struct{}

func (refusedSelectors) EncodeSelector(int, int) (domain.Selector, error) {
	return "", errors.New("the span cannot be encoded")
}

type scene struct {
	vault       *hosttest.Vault
	files       *vaultFiles
	listings    *versionListings
	store       *hosttest.Store
	queue       *hosttest.Queue
	server      *recordingServer
	transcriber *transcribe.Transcriber
}

type versionListings struct {
	mu    sync.Mutex
	paths []string
}

type trackedVersions struct {
	host.TextVersions
	listings *versionListings
}

func (v trackedVersions) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	v.listings.mu.Lock()
	v.listings.paths = append(v.listings.paths, path)
	v.listings.mu.Unlock()
	return v.TextVersions.ListVersions(ctx, path)
}

func newScene(t *testing.T, sessions *scriptedSessions, server *recordingServer, format transcribe.TextFormat) *scene {
	t.Helper()
	vault := hosttest.New("Lectures")
	vault.WriteFile(lecture, "ID3 the bytes of a lecture on the tides")
	store := vault.Store()
	texts := hosttest.NewTexts(vault.Vault().ID, transcribe.PluginID)
	texts.SetStore(transcribe.PluginID, store)
	queue := hosttest.NewQueue()
	files := &vaultFiles{vault: vault}
	listings := &versionListings{}
	transcriber := transcribe.New(transcribe.Deps{
		Host: transcribe.Host{
			Files:     files,
			GetFolder: func(id domain.VaultID) transcribe.Folder { return store.With(id) },
			GetTexts: func(id domain.VaultID) host.TextVersions {
				return trackedVersions{TextVersions: texts.With(id), listings: listings}
			},
			Tasks:        queue,
			Format:       format,
			NotifyRunEnd: func(context.Context, domain.VaultID, string) {},
		},
		Sessions: sessions, Server: server, Report: func(string, error) {},
	})
	t.Cleanup(transcriber.Close)
	return &scene{vault: vault, files: files, listings: listings, store: store, queue: queue, server: server, transcriber: transcriber}
}

func (s *scene) transcribe(t *testing.T) {
	t.Helper()
	vault := s.vault.Vault().ID
	if err := s.transcriber.Start(t.Context(), vault, lecture); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(time.Minute)
	for s.transcriber.IsRunning(vault, lecture) {
		select {
		case <-deadline:
			t.Fatal("the transcription did not end within a minute")
		case <-time.After(time.Millisecond):
		}
	}
}

func (s *scene) readFailure(t *testing.T) string {
	t.Helper()
	tasks := s.queue.ListTasks()
	if len(tasks) != 1 {
		t.Fatalf("the tasks are %+v, want the failed one", tasks)
	}
	return tasks[0].FailureReason
}

func (s *scene) hasTranscript(t *testing.T) bool {
	t.Helper()
	files, err := s.store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file.Name, ".jsonl") {
			return true
		}
	}
	return false
}

func newAccess(token string) accessAnswer {
	return accessAnswer{access: session.Access{Token: token, Addresses: session.Addresses{Server: "https://compute.example.org", SignInServer: ""}}, err: nil}
}

func TestASpanTheFormatCannotEncodeFailsTheTaskAndWritesNoTranscript(t *testing.T) {
	s := newScene(t, &scriptedSessions{answers: []accessAnswer{newAccess("session-1")}}, &recordingServer{}, refusedSelectors{})

	s.transcribe(t)

	if failure := s.readFailure(t); !strings.Contains(failure, "the span cannot be encoded") {
		t.Errorf("the task failed with %q, want the refused span", failure)
	}
	if s.hasTranscript(t) {
		t.Error("a transcript was written")
	}
}

func TestARecordingIsNotSentWithoutASession(t *testing.T) {
	noIdentity := errors.New("this device has no identity")
	s := newScene(t, &scriptedSessions{answers: []accessAnswer{{access: session.Access{}, err: noIdentity}}}, &recordingServer{}, plainSelectors{})

	s.transcribe(t)

	if failure := s.readFailure(t); failure != noIdentity.Error() {
		t.Errorf("the task failed with %q, want the missing session", failure)
	}
	if count := s.server.countRecordings(); count != 0 {
		t.Errorf("the server got %d recordings, want none", count)
	}
}

func TestARecordingIsNotSentAgainWithoutASessionAfterTheSignIn(t *testing.T) {
	signedOut := errors.New("the device was signed out")
	sessions := &scriptedSessions{answers: []accessAnswer{newAccess("session-1"), {access: session.Access{}, err: signedOut}}}
	s := newScene(t, sessions, &recordingServer{answers: []error{session.ErrUnauthenticated}}, plainSelectors{})

	s.transcribe(t)

	if failure := s.readFailure(t); failure != signedOut.Error() {
		t.Errorf("the task failed with %q, want the missing session", failure)
	}
	if count := s.server.countRecordings(); count != 1 || s.hasTranscript(t) {
		t.Errorf("the server got %d recordings, want the refused one alone and no transcript", count)
	}
}

// plainSelectors is a format of selectors that writes a span as its two milliseconds.
type plainSelectors struct{}

func (plainSelectors) EncodeSelector(from, to int) (domain.Selector, error) {
	return domain.Selector(fmt.Sprintf("[%d,%d]", from, to)), nil
}

// vaultFiles is the files of the one vault of the test host, which its window shows.
type vaultFiles struct {
	vault *hosttest.Vault
	mu    sync.Mutex
	reads []string
}

func (f *vaultFiles) ReadFile(ctx context.Context, _ domain.VaultID, path string) ([]byte, error) {
	f.mu.Lock()
	f.reads = append(f.reads, path)
	f.mu.Unlock()
	raw, _, err := f.vault.Read(ctx, path)
	return raw, err
}

func (f *vaultFiles) GetShownVaultID(context.Context) (domain.VaultID, error) {
	return f.vault.Vault().ID, nil
}

func TestAUserRequestGoesBeforeWaitingRecordingsAfterTheFirstRequestFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const (
			first     = "first.mp3"
			automatic = "automatic.mp3"
			manual    = "manual.mp3"
		)
		server := &recordingServer{firstResponse: make(chan struct{}), answers: []error{errors.New("the server refused the first recording")}}
		s := newScene(t, &scriptedSessions{answers: []accessAnswer{newAccess("session-1")}}, server, plainSelectors{})
		vault := s.vault.Vault().ID
		for _, path := range []string{first, automatic, manual} {
			s.vault.WriteFile(path, path)
		}
		for _, path := range []string{first, automatic} {
			if state, err := s.transcriber.StartInBackground(t.Context(), vault, path, nil); err != nil || state != transcribe.StateStarted {
				t.Fatalf("start %s: state %v, error %v", path, state, err)
			}
			synctest.Wait()
		}
		if outcome, err := s.transcriber.Create(t.Context(), vault, manual); err != nil || outcome.State != transcribe.StateStarted {
			t.Fatalf("start %s: outcome %+v, error %v", manual, outcome, err)
		}
		if err := s.transcriber.Start(t.Context(), vault, automatic); !errors.Is(err, transcribe.ErrAlreadyTranscribing) {
			t.Errorf("a duplicate start returned %v, want ErrAlreadyTranscribing", err)
		}
		synctest.Wait()
		if tasks := s.queue.ListTasks(); len(tasks) != 3 {
			t.Errorf("tasks while the server has the first recording: %+v, want three", tasks)
		}
		if !slices.Equal(s.listings.paths, []string{first}) {
			t.Errorf("listed versions of %q before the first response, want only %s", s.listings.paths, first)
		}
		if !slices.Equal(s.files.reads, []string{first}) || !slices.Equal(server.requests, []string{first}) {
			t.Errorf("before the first response, read %q and sent %q, want only %s", s.files.reads, server.requests, first)
		}
		close(server.firstResponse)
		synctest.Wait()
		want := []string{first, manual, automatic}
		if !slices.Equal(s.listings.paths, want) {
			t.Errorf("listed versions of %q, want %q", s.listings.paths, want)
		}
		if !slices.Equal(s.files.reads, want) || !slices.Equal(server.requests, want) {
			t.Errorf("read %q and sent %q, want %q", s.files.reads, server.requests, want)
		}
		if failure := s.readFailure(t); failure != "the server refused the first recording" {
			t.Errorf("the task failed with %q, want the first request's error", failure)
		}
	})
}

func TestCloseEndsWaitingTasksBeforeTheyReadTheirRecordings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := &recordingServer{firstResponse: make(chan struct{})}
		s := newScene(t, &scriptedSessions{answers: []accessAnswer{newAccess("session-1")}}, server, plainSelectors{})
		vault := s.vault.Vault().ID
		if err := s.transcriber.Start(t.Context(), vault, lecture); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if state, err := s.transcriber.StartInBackground(t.Context(), vault, "automatic.mp3", nil); err != nil || state != transcribe.StateStarted {
			t.Fatalf("automatic start: state %v, error %v", state, err)
		}
		if err := s.transcriber.Start(t.Context(), vault, "manual.mp3"); err != nil {
			t.Fatal(err)
		}
		s.transcriber.Close()
		if tasks := s.queue.ListTasks(); len(tasks) != 0 {
			t.Errorf("tasks after closing: %+v, want none", tasks)
		}
		if !slices.Equal(s.files.reads, []string{lecture}) || server.countRecordings() != 1 {
			t.Errorf("read %q and sent %d recordings, want only %s", s.files.reads, server.countRecordings(), lecture)
		}
	})
}
