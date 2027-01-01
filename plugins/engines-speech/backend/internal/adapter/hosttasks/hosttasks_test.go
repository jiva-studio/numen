package hosttasks_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/hosttasks"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

func TestTheTaskShowsWaitingAndProgressInWholeSeconds(t *testing.T) {
	queue := testsupport.NewQueue()
	tasks := hosttasks.New(queue, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	job := ports.Job{Vault: "Lectures", Path: "birds/heron.wav", Origin: ports.ByPerson}
	ctx := t.Context()
	if err := tasks.Start(ctx, job); err != nil {
		t.Fatal(err)
	}
	tasks.ShowDownload(ctx, job)
	tasks.ShowQueued(ctx, job)
	tasks.ShowProgress(ctx, job, 1999, 2000)
	tasks.ShowProgress(ctx, job, 2000, 2000)

	start := host.Task{
		ID: "speech-transcription:Lectures:birds/heron.wav", Title: "task.transcribe", Detail: "birds/heron.wav",
		IsUserStarted: true, Unit: host.UnitThings,
		TextSubject: host.TextSubject{VaultID: "Lectures", Path: "birds/heron.wav", Kind: "transcript"},
	}
	waiting := start
	waiting.Title = "task.waitForModel"
	first := start
	first.CompletedCount, first.TotalCount, first.Unit = 1, 2, host.UnitSeconds
	last := first
	last.CompletedCount = 2
	want := []host.Task{start, waiting, start, first, last}
	if reports := queue.ListReports(); !reflect.DeepEqual(reports, want) {
		t.Fatalf("task reports: %+v, want %+v", reports, want)
	}
}

func TestFinishingOneVaultKeepsTheOtherTaskForTheSamePath(t *testing.T) {
	queue := testsupport.NewQueue()
	tasks := hosttasks.New(queue, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	resumed := ports.Job{Vault: "Lectures", Path: "lesson.wav", Origin: ports.Resumed}
	automatic := ports.Job{Vault: "Practice", Path: "lesson.wav", Origin: ports.Automatic}
	ctx := t.Context()
	tasks.ShowProgress(ctx, resumed, 1000, 1999)
	tasks.ShowProgress(ctx, automatic, 1000, 1999)
	shown := queue.ListTasks()
	if len(shown) != 2 || !shown[0].IsUserStarted || shown[1].IsUserStarted {
		t.Fatalf("resumed and automatic tasks: %+v", shown)
	}
	if shown[0].TotalCount != 1 || shown[1].TotalCount != 1 {
		t.Fatalf("recording lengths in seconds: %+v", shown)
	}
	tasks.Finish(ctx, resumed)
	if remaining := queue.ListTasks(); !reflect.DeepEqual(remaining, shown[1:]) {
		t.Fatalf("tasks after finishing the resumed recording: %+v", remaining)
	}
}

func TestOnlyAModelFailureAsksForTheDownload(t *testing.T) {
	for _, tc := range []struct {
		reason error
		want   string
	}{
		{ports.ErrNoModel, "error.modelNotDownloaded"},
		{ports.ErrModelMissing, "error.modelNotDownloaded"},
		{errors.New("damaged recording"), "error.notTranscribed"},
	} {
		queue := testsupport.NewQueue()
		tasks := hosttasks.New(queue, func(what string, err error) { t.Errorf("%s: %v", what, err) })
		job := ports.Job{Vault: "Lectures", Path: "lesson.wav", Origin: ports.ByPerson}
		tasks.Fail(t.Context(), job, fmt.Errorf("transcribe: %w", tc.reason))
		shown := queue.ListTasks()
		if len(shown) != 1 || shown[0].FailureReason != tc.want || shown[0].Title != "task.transcribe" {
			t.Errorf("task for %v: %+v, want %q", tc.reason, shown, tc.want)
		}
	}
}

func TestTheQueueErrorReachesTheCallerOrTheReporter(t *testing.T) {
	queue := testsupport.NewQueue()
	job := ports.Job{Vault: "Lectures", Path: "lesson.wav", Origin: ports.ByPerson}
	rejected := errors.New("queue unavailable")
	queue.SetError("ReportTask", rejected)
	queue.SetError("FinishTask", rejected)
	var reports []string
	tasks := hosttasks.New(queue, func(what string, err error) {
		if !errors.Is(err, rejected) {
			t.Errorf("reported error: %v", err)
		}
		reports = append(reports, what)
	})
	if err := tasks.Start(t.Context(), job); !errors.Is(err, rejected) {
		t.Fatalf("start: %v", err)
	}
	tasks.ShowQueued(t.Context(), job)
	tasks.Finish(t.Context(), job)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	tasks.ShowDownload(ctx, job)
	want := []string{"show the task speech-transcription:Lectures:lesson.wav", "finish the task of lesson.wav"}
	if !reflect.DeepEqual(reports, want) {
		t.Fatalf("reported failures: %v, want %v", reports, want)
	}
}
