package service

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribe"
)

func getCursor(seq int64) host.FileChangeCursor {
	return host.FileChangeCursor{FeedID: "feed", Seq: seq}
}

// setFeed gives the vault a feed that ends at the cursor 9 and holds the recording.
func setFeed(space *testsupport.Space, path string) {
	space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{Next: getCursor(9), IsReset: true})
	space.Feed.SetPage(getCursor(0), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: path, Event: host.EventFileAdded, Seq: 1}}, Next: getCursor(9),
	})
}

func TestARecordingChangedDuringItsRunIsTranscribedAgainWhenTheRunEnds(t *testing.T) {
	const changedSound = "RIFF the bytes of the second edition"
	w := newWire(t)
	setFeed(w.space, lecture)
	w.auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	w.waitUntilStarted(t)
	w.space.Vault.SetFile(lecture, changedSound)
	w.space.Feed.SetPage(getCursor(9), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: lecture, Event: host.EventFileChanged, Seq: 10}}, Next: getCursor(10),
	})

	if err := w.auto.HandleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
		t.Fatal(err)
	}
	close(w.recognizer.release)

	want := []string{domain.HashContent([]byte(lectureSound)), domain.HashContent([]byte(changedSound))}
	deadline := time.After(workDeadline)
	for !slices.Equal(w.listWholeKeys(), want) {
		select {
		case <-deadline:
			t.Fatalf("the transcripts put are %v, want one for each edition: %v", w.listWholeKeys(), want)
		case <-time.After(time.Millisecond):
		}
	}
	for _, task := range w.queue.ListReports() {
		if task.IsUserStarted {
			t.Errorf("the task %+v is shown as started by a person", task)
		}
	}
}

func TestTheRunsOfTheFeedReportTheStateOfTheRequest(t *testing.T) {
	w := newWire(t)
	runs := requestRuns{requests: w.requests}

	if _, err := runs.Start(t.Context(), "Lectures", "assets/missing.wav"); err == nil {
		t.Error("the start of a recording that is not there succeeded")
	}
	if state, err := runs.Start(t.Context(), "Lectures", lecture); err != nil || state != feed.StateStarted {
		t.Fatalf("the first start = %v, %v, want started", state, err)
	}
	w.waitUntilStarted(t)
	if state, err := runs.Start(t.Context(), "Lectures", lecture); err != nil || state != feed.StateRunning {
		t.Errorf("a start during the run = %v, %v, want running", state, err)
	}
	if isRunning, err := runs.IsRunning(t.Context(), "Lectures", lecture); err != nil || !isRunning {
		t.Errorf("IsRunning during the run = %v, %v, want true", isRunning, err)
	}
	close(w.recognizer.release)
	w.waitUntilNoTask(t)
	if isRunning, err := runs.IsRunning(t.Context(), "Lectures", lecture); err != nil || isRunning {
		t.Errorf("IsRunning after the run = %v, %v, want false", isRunning, err)
	}
	whole := domain.TextVersion{Path: lecture, PluginID: transcribe.PluginID, Key: "k", File: "k.jsonl"}
	w.space.Texts.SetVersions(lecture, whole.GetID(), whole)
	if state, err := runs.Start(t.Context(), "Lectures", lecture); err != nil || state != feed.StateDone {
		t.Errorf("a start over the live transcript = %v, %v, want done", state, err)
	}
}

func TestTheMountedPluginStartsTheRecordingsOfTheFeed(t *testing.T) {
	space, queue := testsupport.NewSpace("Lectures"), testsupport.NewQueue()
	space.Vault.SetFile(lecture, lectureSound)
	setFeed(space, lecture)
	auto := mountOver(t, space, queue)
	errStore := errors.New("the store cannot be read")

	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	if err := auto.HandleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
		t.Fatal(err)
	}

	if reports := queue.ListReports(); len(reports) == 0 || reports[0].ID != "transcription:Lectures:"+lecture || reports[0].IsUserStarted {
		t.Errorf("the tasks reported are %+v, want that of the recording as work of the plugin", reports)
	}
	space.Feed.SetError("ListFileChanges", errStore)
	if err := auto.HandleEvent(t.Context(), "onFilesChanged:Lectures"); !errors.Is(err, errStore) {
		t.Errorf("HandleEvent = %v, want %v", err, errStore)
	}
}
