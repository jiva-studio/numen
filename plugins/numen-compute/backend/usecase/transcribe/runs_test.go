package transcribe_test

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

func TestNothingStartsAfterTheClose(t *testing.T) {
	s := newScene(t)

	s.transcriber.Close()

	if err := s.transcriber.Start(t.Context(), lectures, lecture); err == nil {
		t.Error("Start began a transcription after the close")
	}
	if _, err := s.transcriber.Create(t.Context(), lectures, lecture); err == nil {
		t.Error("Create began a transcription after the close")
	}
	if _, err := s.transcriber.StartInBackground(t.Context(), lectures, lecture, nil); err == nil {
		t.Error("StartInBackground began a transcription after the close")
	}
	if s.transcriber.IsRunning(lectures, lecture) {
		t.Error("a transcription runs after the close")
	}
	s.checkNoTask(t)
	s.checkSent(t)
}

func TestARecordingThatIsBeingTranscribedIsAnsweredRunningWithoutListingItsVersions(t *testing.T) {
	s := newScene(t)
	release := s.server.hold()
	defer release()
	s.start(t, lecture)
	s.space.Texts.SetError("ListVersions", errHost)

	state, backgroundErr := s.transcriber.StartInBackground(t.Context(), lectures, lecture, nil)
	outcome, createErr := s.transcriber.Create(t.Context(), lectures, lecture)

	if state != transcribe.StateRunning || backgroundErr != nil {
		t.Errorf("StartInBackground = %v, %v, want running", state, backgroundErr)
	}
	if outcome.State != transcribe.StateRunning || outcome.TaskID == "" || createErr != nil {
		t.Errorf("Create = %+v, %v, want running with the id of the task", outcome, createErr)
	}
}

func TestABackgroundStartOvertakenByAPersonIsAnsweredRunning(t *testing.T) {
	s := newScene(t)
	release := s.server.hold()
	defer release()
	s.texts.onList = func() { s.start(t, lecture) }

	state, err := s.transcriber.StartInBackground(t.Context(), lectures, lecture, nil)

	if state != transcribe.StateRunning || err != nil {
		t.Errorf("StartInBackground = %v, %v, want the run the person started", state, err)
	}
	release()
	s.waitUntilNoRun(t, lecture)
	s.checkSent(t, lectureSound)
}

func TestAUserRequestGoesBeforeWaitingRecordingsAfterTheFirstRequestFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const (
			first     = "first.mp3"
			automatic = "automatic.mp3"
			manual    = "manual.mp3"
		)
		s := newScene(t)
		s.server.answers = []error{errors.New("the server is busy")}
		release := s.server.hold()
		for _, path := range []string{first, automatic, manual} {
			s.space.Vault.SetFile(path, path)
		}
		for _, path := range []string{first, automatic} {
			s.startInBackground(t, path, nil)
			synctest.Wait()
		}
		if outcome, err := s.transcriber.Create(t.Context(), lectures, manual); err != nil || outcome.State != transcribe.StateStarted {
			t.Fatalf("start %s: outcome %+v, error %v", manual, outcome, err)
		}
		if err := s.transcriber.Start(t.Context(), lectures, automatic); !errors.Is(err, transcribe.ErrAlreadyTranscribing) {
			t.Errorf("a start of a waiting recording returned %v, want %v", err, transcribe.ErrAlreadyTranscribing)
		}
		synctest.Wait()
		if tasks := s.tasks.ListTasks(); len(tasks) != 3 {
			t.Errorf("the tasks while the server has the first recording are %+v, want three", tasks)
		}
		s.checkOrder(t, first)

		release()
		synctest.Wait()

		s.checkOrder(t, first, manual, automatic)
		s.checkFailure(t, first, "error.notTranscribed")
	})
}

func (s *scene) checkOrder(t *testing.T, want ...string) {
	t.Helper()
	if got := slices.Compact(s.texts.listPaths()); !slices.Equal(got, want) {
		t.Errorf("listed the versions of %q, want %q", got, want)
	}
	if got := s.space.Vault.ListReads(); !slices.Equal(got, want) {
		t.Errorf("read %q, want %q", got, want)
	}
	s.checkSent(t, want...)
}

func TestCloseEndsTheRunningAndTheWaitingTranscriptionsWithoutAFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScene(t)
		release := s.server.hold()
		defer release()
		s.start(t, lecture)
		synctest.Wait()
		s.startInBackground(t, neapTide, nil)
		s.start(t, "manual.mp3")

		s.transcriber.Close()

		s.checkNoTask(t)
		s.checkReports(t)
		s.checkSent(t, lectureSound)
		if reads := s.space.Vault.ListReads(); !slices.Equal(reads, []string{lecture}) {
			t.Errorf("read %q, want only %s", reads, lecture)
		}
	})
}

func TestABackgroundRunCallsRetryOnceWhenItDidNotReachTheRecording(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(s *scene, release func())
		want int
		task string
	}{
		{"the versions cannot be listed at its turn", func(s *scene, release func()) {
			s.space.Texts.SetError("ListVersions", errHost)
			release()
		}, 1, "error.notTranscribed"},
		{"it is canceled by the close", func(s *scene, _ func()) { s.transcriber.Close() }, 1, ""},
		{"it is transcribed", func(_ *scene, release func()) { release() }, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newScene(t)
				release := s.server.hold()
				defer release()
				s.start(t, lecture)
				synctest.Wait()
				retries := 0
				s.startInBackground(t, neapTide, func() { retries++ })

				tc.end(s, release)
				synctest.Wait()

				if retries != tc.want {
					t.Errorf("retry was called %d times, want %d", retries, tc.want)
				}
				if tc.task == "" {
					s.checkNoTask(t)
				} else {
					s.checkFailure(t, neapTide, tc.task)
				}
			})
		})
	}
}

func TestAWaitingRecordingWithALiveTranscriptAtItsTurnIsNotSent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newScene(t)
		release := s.server.hold()
		defer release()
		s.start(t, lecture)
		synctest.Wait()
		s.startInBackground(t, neapTide, nil)
		version := newTranscriptVersion(neapTide, "ID3 the bytes of a lecture on the neap tide")
		s.space.Texts.SetVersions(neapTide, version.GetID(), version)

		release()
		synctest.Wait()

		s.checkSent(t, lectureSound)
		s.checkNoTask(t)
	})
}
