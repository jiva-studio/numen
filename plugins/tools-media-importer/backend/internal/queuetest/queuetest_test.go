package queuetest

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

func TestLogTracksFinishedAndFailedTasks(t *testing.T) {
	ctx := t.Context()
	log := NewLog()

	if err := log.ReportTask(ctx, host.Task{ID: "t1", Title: "running"}); err != nil {
		t.Fatalf("ReportTask(running): %v", err)
	}
	if err := log.FinishTask(ctx, "t1"); err != nil {
		t.Fatalf("FinishTask: %v", err)
	}
	log.WaitForEnd(t, "t1")

	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := log.ReportTask(ctx, host.Task{ID: "t2", Title: "failed", FailureReason: "boom"}); err != nil {
			t.Errorf("ReportTask(failed): %v", err)
		}
	}()
	log.WaitForEnd(t, "t2")
	<-done
}
