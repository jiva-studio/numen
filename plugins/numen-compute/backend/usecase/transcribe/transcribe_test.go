package transcribe_test

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

func TestARecordingIsSentAsItIsAndItsTranscriptIsRecorded(t *testing.T) {
	s := newScene(t)

	s.transcribe(t, lecture)

	want := request{address: "https://compute.example.org", token: "session-1", content: lectureSound, contentType: "audio/mpeg"}
	if sent := s.server.listRequests(); !slices.Equal(sent, []request{want}) {
		t.Errorf("the server got %+v, want %+v", sent, want)
	}
	hash := domain.HashContent([]byte(lectureSound))
	put := host.TextPut{
		Path: lecture, Key: hash + "-en", Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: "transcript", InputHash: hash, InputSize: int64(len(lectureSound)),
		Segments: []domain.TextSegment{{Text: "The spring tide comes twice a month.\n", Selector: "[240,2500]"}},
	}
	if puts := s.space.Texts.ListPuts(); !reflect.DeepEqual(puts, []host.TextPut{put}) {
		t.Errorf("the versions put are %+v, want %+v", puts, put)
	}
	s.checkNoTask(t)
	s.checkReports(t)
	s.transcriber.Close()
	if !slices.Equal(s.ended, []string{"Lectures " + lecture}) {
		t.Errorf("the ends of the runs %q were notified, want that of the lecture", s.ended)
	}
}

func TestARecordingIsTranscribedAgainInAnotherLanguage(t *testing.T) {
	s := newScene(t)
	s.transcribe(t, lecture)
	s.language = "ru"

	s.transcribe(t, lecture)

	if sent := s.server.listRequests(); len(sent) != 2 {
		t.Errorf("the server got %d requests, want one for each language", len(sent))
	}
	hash := domain.HashContent([]byte(lectureSound))
	if puts := s.space.Texts.ListPuts(); len(puts) != 2 || puts[1].Key != hash+"-ru" || puts[1].InputHash != hash {
		t.Errorf("the versions put are %+v, want the second of the Russian transcript", puts)
	}
}

func TestACommandWithoutAVaultTranscribesInTheShownVault(t *testing.T) {
	s := newScene(t)

	if err := s.transcriber.Start(t.Context(), "", lecture); err != nil {
		t.Fatal(err)
	}
	s.waitUntilNoRun(t, lecture)

	s.checkPutPaths(t, lecture)
}

func TestACommandFailsWhenTheHostCannotNameTheShownVault(t *testing.T) {
	s := newScene(t)
	s.space.Vault.SetError("GetVault", errHost)

	if err := s.transcriber.Start(t.Context(), "", lecture); !errors.Is(err, errHost) {
		t.Errorf("Start = %v, want %v", err, errHost)
	}
	s.checkNoTask(t)
}

func TestARecordingOfAFormatThePluginDoesNotListIsSentAsBytesOfUnknownType(t *testing.T) {
	const webm = "Lectures/spring-tide.weba"
	s := newScene(t)
	s.space.Vault.SetFile(webm, lectureSound)

	s.transcribe(t, webm)

	if sent := s.server.listRequests(); len(sent) != 1 || sent[0].contentType != "application/octet-stream" {
		t.Errorf("the server got %+v, want the bytes as of unknown type", sent)
	}
}

func TestCreateRejectsARequestWithoutAVaultAndAFileThatIsNoRecording(t *testing.T) {
	s := newScene(t)

	if _, err := s.transcriber.Create(t.Context(), "", lecture); err == nil {
		t.Error("a request without a vault was accepted")
	}
	_, err := s.transcriber.Create(t.Context(), lectures, "Lectures/tides.md")

	checkErrorText(t, err, "Lectures/tides.md")
	s.checkNoTask(t)
}

// brokenSelectors is the format of the plugin that cannot encode a span.
type brokenSelectors struct{ transcriptjson.Codec }

func (brokenSelectors) EncodeSelector(int, int) (domain.Selector, error) {
	return "", errors.New("the span cannot be encoded")
}

func TestASpanTheFormatCannotEncodeFailsTheTaskAndWritesNoTranscript(t *testing.T) {
	s := newSceneOf(t, brokenSelectors{})

	s.transcribe(t, lecture)

	s.checkFailure(t, lecture, "error.notTranscribed")
	s.checkPutPaths(t)
}

func TestATranscriptionReturnsTheErrorOfEachCallOfTheHost(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(*scene)
		want string
		sent int
	}{
		{"the read of the recording", func(s *scene) { s.space.Vault.SetError("Read", errHost) }, "read " + lecture + ": the host went away", 0},
		{"the lookup of the transcript", func(s *scene) { s.space.Texts.SetError("ListVersions", errHost) }, "the host went away", 0},
		{"the put of the version", func(s *scene) { s.space.Texts.SetError("PutVersion", errHost) }, "the host went away", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			tc.fail(s)

			s.transcribe(t, lecture)

			s.checkFailure(t, lecture, "error.notTranscribed")
			s.checkReports(t, "transcribe "+lecture+": "+tc.want)
			if sent := len(s.server.listRequests()); sent != tc.sent {
				t.Errorf("the server got %d recordings, want %d", sent, tc.sent)
			}
			s.checkPutPaths(t)
		})
	}
}

func TestARecordingIsSentAgainAfterANewSignIn(t *testing.T) {
	s := newScene(t)
	s.sessions.answers = []accessAnswer{newAccess("session-1"), newAccess("session-2")}
	s.server.answers = []error{session.ErrUnauthenticated}

	s.transcribe(t, lecture)

	sent := s.server.listRequests()
	if len(sent) != 2 || sent[1].token != "session-2" || sent[1].content != lectureSound || !slices.Equal(s.sessions.refreshed, []string{"session-1"}) {
		t.Errorf("the server got %+v after a refresh of %q, want the recording with each token", sent, s.sessions.refreshed)
	}
	s.checkPutPaths(t, lecture)
}

func TestAFailedSignInFailsTheTask(t *testing.T) {
	signedOut := errors.New("the device was signed out")
	for _, tc := range []struct {
		name       string
		answers    []accessAnswer
		refreshErr error
		sent       int
	}{
		{"the first access", []accessAnswer{{err: signedOut}}, nil, 0},
		{"the refresh", []accessAnswer{newAccess("session-1")}, signedOut, 1},
		{"the access after the refresh", []accessAnswer{newAccess("session-1"), {err: signedOut}}, nil, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			s.sessions.answers, s.sessions.refreshErr = tc.answers, tc.refreshErr
			s.server.answers = []error{session.ErrUnauthenticated}

			s.transcribe(t, lecture)

			s.checkFailure(t, lecture, "error.notTranscribed")
			if sent := len(s.server.listRequests()); sent != tc.sent {
				t.Errorf("the server got %d recordings, want %d", sent, tc.sent)
			}
			s.checkPutPaths(t)
		})
	}
}

func TestATaskTheHostDoesNotShowStartsNoTranscription(t *testing.T) {
	s := newScene(t)
	s.tasks.SetError("ReportTask", errHost)

	if err := s.transcriber.Start(t.Context(), lectures, lecture); !errors.Is(err, errHost) {
		t.Errorf("Start = %v, want %v", err, errHost)
	}
	if s.transcriber.IsRunning(lectures, lecture) {
		t.Error("the recording is transcribed without a task")
	}
	s.transcriber.Close()
	s.checkSent(t)
}

func TestAFailedFinishOfATaskIsReported(t *testing.T) {
	s := newScene(t)
	s.tasks.SetError("FinishTask", errHost)

	s.transcribe(t, lecture)

	s.checkReports(t, "finish the task of "+lecture+": the host went away")
}

func TestAReadThatIsCanceledIsNoFailure(t *testing.T) {
	s := newScene(t)
	s.space.Vault.SetError("Read", context.Canceled)

	s.transcribe(t, lecture)

	s.checkNoTask(t)
	s.checkReports(t)
}

func TestAFailureTheHostDoesNotShowIsReportedWithTheFailure(t *testing.T) {
	s := newScene(t)
	s.server.answers = []error{errors.New("the recording is too long")}
	s.tasks.SetError("ReportTask failure", errHost)

	s.transcribe(t, lecture)

	s.checkReports(t, "show the failure of "+lecture+": the host went away", "transcribe "+lecture+": the recording is too long")
}

func TestTheHostHasTenSecondsForEachReportOfATask(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScene(t)
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		want, _ := ctx.Deadline()

		s.start(t, lecture)
		synctest.Wait()

		if deadlines := s.tasks.ListDeadlines(); !slices.EqualFunc(deadlines, []time.Time{want, want}, time.Time.Equal) {
			t.Errorf("the start and the finish must be reported by %v, want %v for both", deadlines, want)
		}
	})
}

func TestATaskIsStartedByAPersonOnlyWhenAPersonRequestedIt(t *testing.T) {
	s := newScene(t)
	release := s.server.hold()
	defer release()

	s.start(t, lecture)
	s.startInBackground(t, neapTide, nil)

	for i, want := range []struct {
		path          string
		isUserStarted bool
	}{{lecture, true}, {neapTide, false}} {
		tasks := s.tasks.ListTasks()
		if len(tasks) != 2 || !reflect.DeepEqual(tasks[i], host.Task{
			ID: "compute-transcription:Lectures:" + want.path, Title: "task.transcribe", Detail: want.path,
			IsUserStarted: want.isUserStarted, CompletedCount: 0, TotalCount: 0, Unit: host.UnitThings, FailureReason: "",
		}) {
			t.Errorf("the tasks are %+v, want that of %s started by a person: %v", tasks, want.path, want.isUserStarted)
		}
	}
}

func TestEachTranscriptionUsesTheSessionsOfItsStarter(t *testing.T) {
	s := newScene(t)
	personSessions := &scriptedSessions{answers: []accessAnswer{newAccess("session-of-the-person")}}
	s.deps.GetSessions = func(isUserStarted bool) ports.AccessSessions {
		if isUserStarted {
			return personSessions
		}
		return s.sessions
	}
	s.restart(t)

	s.start(t, lecture)
	s.startInBackground(t, neapTide, nil)
	s.waitUntilNoRun(t, lecture)
	s.waitUntilNoRun(t, neapTide)

	sent := s.server.listRequests()
	if len(sent) != 2 || sent[0].token != "session-of-the-person" || sent[1].token != "session-1" {
		t.Errorf("the server got %+v, want the lecture with the session of the person and the other recording with that of the device", sent)
	}
}

func TestAKnownFailureIsAKeyInTheTaskAndWholeInTheLog(t *testing.T) {
	refused := errors.New("the Compute server answered 503 Service Unavailable")
	for _, tc := range []struct {
		err    error
		want   string
		params map[string]string
	}{
		{errors.Join(session.ErrUnreachable, refused), "error.serverUnreachable", nil},
		{session.LimitReachedError{Until: time.Unix(1_798_761_600, 0), IsFreeUsePaused: true}, "error.freeUsePaused", nil},
		{session.SignInLimitedError{RetryAfter: 90 * time.Second}, "error.signInLimited", map[string]string{"minutes": "2"}},
		{session.SignInLimitedError{RetryAfter: 0}, "error.signInLimited", map[string]string{"minutes": "1"}},
	} {
		t.Run(tc.want, func(t *testing.T) {
			s := newScene(t)
			s.sessions.answers = []accessAnswer{{err: tc.err}}

			s.transcribe(t, lecture)

			s.checkFailure(t, lecture, tc.want)
			if params := s.tasks.ListTasks()[0].Params; !maps.Equal(params, tc.params) {
				t.Errorf("params = %v, want %v", params, tc.params)
			}
			s.checkReports(t, "transcribe "+lecture+": "+tc.err.Error())
		})
	}
}

func TestStartReturnsErrAlreadyTranscribingForARunningRecording(t *testing.T) {
	s := newScene(t)
	release := s.server.hold()
	defer release()
	s.start(t, lecture)

	err := s.transcriber.Start(t.Context(), lectures, lecture)

	if !errors.Is(err, transcribe.ErrAlreadyTranscribing) {
		t.Errorf("Start = %v, want %v", err, transcribe.ErrAlreadyTranscribing)
	}
	checkErrorText(t, err, lecture)
}
