package transcribe_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/transcribe"
)

func TestStartReturnsTheErrorReadingTheShownVault(t *testing.T) {
	s := newScene(t)
	s.space.Vault.SetError("GetVault", errDecoder)
	if err := s.Start(t.Context(), "", heron); !errors.Is(err, errDecoder) {
		t.Fatalf("start returned %v, want the vault error", err)
	}
	if reads := s.space.Vault.ListReads(); len(reads) != 0 {
		t.Errorf("read files %v after the vault lookup failed", reads)
	}
}

func TestCreateReportsTheErrorReadingTheRecording(t *testing.T) {
	s := newScene(t)
	s.space.Vault.SetError("Read "+heron, errDecoder)
	out, err := s.Create(t.Context(), lectures, heron)
	if out != (transcribe.Outcome{}) || !errors.Is(err, errDecoder) {
		t.Fatalf("create returned %+v, %v, want the read error", out, err)
	}
	if tasks := s.queue.ListReports(); len(tasks) != 0 {
		t.Errorf("started tasks %+v", tasks)
	}
}

func TestBothStartsRequireTheListOfVersions(t *testing.T) {
	s := newScene(t)
	s.space.Texts.SetError("ListVersions "+heron, errDecoder)
	out, err := s.Create(t.Context(), lectures, heron)
	if out != (transcribe.Outcome{}) || !errors.Is(err, errDecoder) {
		t.Errorf("create returned %+v, %v, want the listing error", out, err)
	}
	state, err := s.startAutomatic(t, heron, nil)
	if state != 0 || !errors.Is(err, errDecoder) {
		t.Errorf("automatic start returned %v, %v, want the listing error", state, err)
	}
	if tasks := s.queue.ListReports(); len(tasks) != 0 {
		t.Errorf("started tasks %+v", tasks)
	}
}

func TestCreateUsesTheLanguageOfTheRecording(t *testing.T) {
	s := newScene(t)
	s.tag = "en"
	out, err := s.Create(t.Context(), lectures, heron)
	if err != nil || out.State != transcribe.StateStarted {
		t.Fatalf("create returned %+v, %v", out, err)
	}
	<-s.ended
	if opened := s.shelf.recognizer.ListOpened(); !slices.Equal(opened, []string{"file en"}) {
		t.Errorf("the recognizer opened %v", opened)
	}
	if got := s.getText(s.getKey("en")); got != wholeText {
		t.Errorf("the English transcript is %q", got)
	}
}

func TestCreateReturnsTheErrorAfterTheRegistryCloses(t *testing.T) {
	s := newScene(t)
	s.runs.Close()
	out, err := s.Create(t.Context(), lectures, heron)
	if err == nil || out.State != 0 {
		t.Errorf("create returned %+v, %v after closing", out, err)
	}
}

func TestStartDetectsAClaimDuringTheSoundCheck(t *testing.T) {
	s := newScene(t)
	s.onOpen = func() {
		claimed, err := s.runs.Claim(lectures, heron)
		if err != nil || !claimed {
			t.Fatalf("claim returned %v, %v", claimed, err)
		}
		t.Cleanup(func() {
			s.runs.Release(lectures, heron)
			s.runs.End()
		})
	}
	if err := s.Start(t.Context(), lectures, heron); !errors.Is(err, transcribe.ErrAlreadyTranscribing) {
		t.Errorf("start returned %v, want ErrAlreadyTranscribing", err)
	}
	if tasks := s.queue.ListReports(); len(tasks) != 0 {
		t.Errorf("started tasks %+v for an existing run", tasks)
	}
}

func TestTaskRejectionReleasesTheRecording(t *testing.T) {
	s := newScene(t)
	s.queue.SetError("ReportTask", errDecoder)
	if err := s.Start(t.Context(), lectures, heron); !errors.Is(err, errDecoder) {
		t.Fatalf("start returned %v, want the task error", err)
	}
	if s.IsRunning(lectures, heron) || len(s.space.Folder.ListNames()) != 0 {
		t.Fatal("the rejected task kept a claim or a request")
	}
	s.queue.SetError("ReportTask", nil)
	s.transcribe(t)
}

func TestResumeReturnsTheRequestReadError(t *testing.T) {
	s := newScene(t)
	s.space.Folder.SetError("Read requests.json", errDecoder)
	if err := s.Resume(t.Context(), lectures); !errors.Is(err, errDecoder) {
		t.Errorf("resume returned %v, want the read error", err)
	}
}

func TestResumeRemovesUnsupportedRequestsAndKeepsRequestsForMissingModels(t *testing.T) {
	s := newScene(t)
	s.shelf.missing = true
	s.space.Folder.SetFile("requests.json", `{"requests":[{"path":"birds/gone.wav","language":"la"},{"path":"birds/heron.wav","language":"ru"}]}`)
	if err := s.Resume(t.Context(), lectures); err != nil {
		t.Fatal(err)
	}
	if got := s.space.Folder.GetFile("requests.json"); got != `{"requests":[{"path":"birds/heron.wav","language":"ru"}]}` {
		t.Errorf("the remaining requests are %s", got)
	}
	if tasks := s.queue.ListReports(); len(tasks) != 0 {
		t.Errorf("started tasks %+v", tasks)
	}
}

func TestResumeReturnsTheTaskErrorAndKeepsTheRequest(t *testing.T) {
	s := newScene(t)
	const request = `{"requests":[{"path":"birds/heron.wav","language":"ru"}]}`
	s.space.Folder.SetFile("requests.json", request)
	s.queue.SetError("ReportTask", errDecoder)
	if err := s.Resume(t.Context(), lectures); !errors.Is(err, errDecoder) {
		t.Errorf("resume returned %v, want the task error", err)
	}
	if s.IsRunning(lectures, heron) || s.space.Folder.GetFile("requests.json") != request {
		t.Error("the failed resume kept the claim or lost the request")
	}
}

func TestCanceledAutomaticRunRetriesWithoutReportingAFailure(t *testing.T) {
	s := newScene(t)
	s.shelf.recognizer.OnPiece = func(int) error { return context.Canceled }
	retries := 0
	if _, err := s.startAutomatic(t, heron, func() { retries++ }); err != nil {
		t.Fatal(err)
	}
	<-s.ended
	if retries != 1 || len(s.reported) != 0 || len(s.queue.ListTasks()) != 0 {
		t.Errorf("retries %d, reports %v, tasks %+v", retries, s.reported, s.queue.ListTasks())
	}
}

func TestAutomaticRunReportsADecoderFailureOnce(t *testing.T) {
	s := newScene(t)
	s.shelf.recognizer.OnPiece = func(int) error { return errDecoder }
	retries := 0
	if _, err := s.startAutomatic(t, heron, func() { retries++ }); err != nil {
		t.Fatal(err)
	}
	<-s.ended
	if retries != 0 || len(s.reported) != 1 || !errors.Is(s.reported[0], errDecoder) {
		t.Errorf("retries %d, reports %v", retries, s.reported)
	}
	if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason != "error.notTranscribed" {
		t.Errorf("the tasks are %+v, want a failed transcription", tasks)
	}
}
