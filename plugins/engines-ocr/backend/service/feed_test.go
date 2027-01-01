package service

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/engines"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/recognition"
)

func getCursor(seq int64) host.FileChangeCursor {
	return host.FileChangeCursor{FeedID: "feed", Seq: seq}
}

func setFeed(space *testsupport.Space) {
	space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{Next: getCursor(9), IsReset: true})
	space.Feed.SetPage(getCursor(0), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: scanPath, Event: host.EventFileAdded, Seq: 1}}, Next: getCursor(9),
	})
}

func TestTheMountedPluginRecognizesAScanAgainThatChangedDuringItsRun(t *testing.T) {
	s := newToolFixture(t)
	setFeed(s.space)
	holder := engines.NewHolder(settings.NewDefaultConfig(), func(context.Context, settings.Config) (engines.Recognizer, error) {
		return s.recognizer, nil
	}, noopCloseReporter{})
	srv := server.New()
	auto, err := mount(srv, newStubHost(s.space, s.queue), newFeeds(s.space), holder)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := srv.Close(); err != nil {
			t.Error(err)
		}
	})
	auto.UpdateSettings(t.Context(), map[string]string{settings.SettingRecognizeMode: "always"})
	s.waitUntilStarted(t)
	const edition = "%PDF the second edition"
	s.space.Vault.SetFile(scanPath, edition)
	s.space.Feed.SetPage(getCursor(9), host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: scanPath, Event: host.EventFileChanged, Seq: 10}}, Next: getCursor(10),
	})

	if err := auto.HandleEvent(t.Context(), "onFilesChanged:Physics"); err != nil {
		t.Fatal(err)
	}
	close(s.recognizer.release)

	waitUntil(t, "both editions are recognized", func() bool { return len(s.space.Texts.ListPuts()) == 2 })
	if last := s.space.Texts.ListPuts()[1]; last.InputHash != domain.HashContent([]byte(edition)) {
		t.Errorf("the last version put is %+v, want that of the second edition", last)
	}
	for _, task := range s.queue.ListReports() {
		if task.IsUserStarted {
			t.Errorf("the task %+v is shown as started by a person", task)
		}
	}
}

func TestTheRunsOfTheFeedReportTheStateOfTheLauncher(t *testing.T) {
	s := newToolFixture(t)
	runs := launchRuns{launcher: s.launcher}

	if _, err := runs.Start(t.Context(), "Physics", "books/missing.pdf", settings.ModeAlways); err == nil {
		t.Error("the start of a file that is not there succeeded")
	}
	if state, err := runs.Start(t.Context(), "Physics", scanPath, settings.ModeAlways); err != nil || state != feed.StateStarted {
		t.Fatalf("the first start = %v, %v, want started", state, err)
	}
	s.waitUntilStarted(t)
	if state, err := runs.Start(t.Context(), "Physics", scanPath, settings.ModeAlways); err != nil || state != feed.StateRunning {
		t.Errorf("a start during the run = %v, %v, want running", state, err)
	}
	if isRunning, err := runs.IsRunning(t.Context(), "Physics", scanPath); err != nil || !isRunning {
		t.Errorf("IsRunning during the run = %v, %v, want true", isRunning, err)
	}
	runs.Cancel("Physics", scanPath)
	waitUntil(t, "the canceled run ended", func() bool { return len(s.queue.ListTasks()) == 0 })
	if puts := s.space.Texts.ListPuts(); len(puts) != 0 {
		t.Errorf("the canceled run put %+v", puts)
	}
	version := domain.TextVersion{Path: scanPath, PluginID: PluginID, Key: recognition.VersionKey}
	s.space.Texts.SetVersions(scanPath, version.GetID(), version)
	if state, err := runs.Start(t.Context(), "Physics", scanPath, settings.ModeAlways); err != nil || state != feed.StateDone {
		t.Errorf("a start over the live recognition = %v, %v, want done", state, err)
	}
}
