package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/hostclient"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribe"
)

func getCursor(seq int64) host.FileChangeCursor {
	return host.FileChangeCursor{FeedID: "feed", Seq: seq}
}

func setFeed(space *testsupport.Space, path string) {
	space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{Next: getCursor(9), IsReset: true})
	space.Feed.SetPage(getCursor(0), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: path, Event: host.EventFileAdded, Seq: 1}}, Next: getCursor(9),
	})
}

// heldReader reads a file once release is closed. The first read closes started.
type heldReader struct {
	hostclient.VaultReader
	started func()
	release <-chan struct{}
}

func (r heldReader) Read(ctx context.Context, path string) ([]byte, domain.FileStat, error) {
	raw, stat, err := r.VaultReader.Read(ctx, path)
	r.started()
	select {
	case <-r.release:
		return raw, stat, err
	case <-ctx.Done():
		return nil, domain.FileStat{}, ctx.Err()
	}
}

// The host has the whole transcript of both editions, so a run needs no model: it deletes the state it finds.
func TestTheMountedPluginTranscribesARecordingAgainThatChangedDuringItsRun(t *testing.T) {
	const changedSound = "RIFF the bytes of the second edition"
	space, queue := testsupport.NewSpace("Lectures"), testsupport.NewQueue()
	space.Vault.SetFile(lecture, lectureSound)
	setFeed(space, lecture)
	var whole []domain.TextVersion
	for _, sound := range []string{lectureSound, changedSound} {
		key := domain.HashContent([]byte(sound))
		whole = append(whole, domain.TextVersion{Path: lecture, PluginID: transcribe.PluginID, Key: key})
		space.Folder.SetFile(key+".state.json", `{"failure":"the model crashed"}`)
	}
	space.Texts.SetVersions(lecture, "", whole...)
	startCh, releaseCh := make(chan struct{}), make(chan struct{})
	started, release := sync.OnceFunc(func() { close(startCh) }), sync.OnceFunc(func() { close(releaseCh) })
	hosted := newStubHost(space, queue)
	hosted.GetVault = func(domain.VaultID) hostclient.VaultReader {
		return heldReader{VaultReader: space.NewReader(), started: started, release: releaseCh}
	}
	auto := mountOver(t, hosted)
	t.Cleanup(release)
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	select {
	case <-startCh:
	case <-time.After(workDeadline):
		t.Fatalf("no recording was read within %v; tasks %+v", workDeadline, queue.ListTasks())
	}

	space.Vault.SetFile(lecture, changedSound)
	space.Feed.SetPage(getCursor(9), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: lecture, Event: host.EventFileChanged, Seq: 10}}, Next: getCursor(10),
	})
	if err := auto.HandleEvent(t.Context(), "onFilesChanged:Lectures"); err != nil {
		t.Fatal(err)
	}
	release()

	deadline := time.After(workDeadline)
	for len(listStateFiles(space)) > 0 {
		select {
		case <-deadline:
			t.Fatalf("the states %v are left, want a run for each edition", listStateFiles(space))
		case <-time.After(time.Millisecond):
		}
	}
	for _, task := range queue.ListReports() {
		if task.IsUserStarted {
			t.Errorf("the task %+v is shown as started by a person", task)
		}
	}
}

func listStateFiles(space *testsupport.Space) []string {
	return slices.DeleteFunc(space.Folder.ListNames(), func(name string) bool { return !strings.HasSuffix(name, ".state.json") })
}

func listWholeKeys(space *testsupport.Space) []string {
	var keys []string
	for _, put := range space.Texts.ListPuts() {
		if put.Path == lecture && !put.IsPartial && !slices.Contains(keys, put.Key) {
			keys = append(keys, put.Key)
		}
	}
	return keys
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
	whole := domain.TextVersion{Path: lecture, PluginID: transcribe.PluginID, Key: "k"}
	w.space.Texts.SetVersions(lecture, whole.GetID(), whole)
	if state, err := runs.Start(t.Context(), "Lectures", lecture); err != nil || state != feed.StateDone {
		t.Errorf("a start over the live transcript = %v, %v, want done", state, err)
	}
}

func TestTheMountedPluginStartsTheRecordingsOfTheFeed(t *testing.T) {
	space, queue := testsupport.NewSpace("Lectures"), testsupport.NewQueue()
	space.Vault.SetFile(lecture, lectureSound)
	setFeed(space, lecture)
	auto := mountOver(t, newStubHost(space, queue))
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
