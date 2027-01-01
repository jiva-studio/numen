package recognition

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
)

func (s *scene) newLauncher(t *testing.T) *Launcher {
	t.Helper()
	launcher := NewLauncher(s.recognitions, pluginID, func(context.Context, domain.VaultID, string) {})
	t.Cleanup(launcher.Close)
	return launcher
}

func TestAutomaticRecognitionChecksTheTextLayerBeforeOpeningTheModel(t *testing.T) {
	for _, tc := range []struct {
		name         string
		path         string
		mode         settings.RecognizeMode
		hasTextLayer bool
		isSkipped    bool
	}{
		{"PDF with text", "books/text.PDF", settings.ModeWhenNoTextLayer, true, true},
		{"PDF without text", book, settings.ModeWhenNoTextLayer, false, false},
		{"PDF in always mode", book, settings.ModeAlways, true, false},
		{"image", "board.png", settings.ModeWhenNoTextLayer, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			s.space.Vault.SetFile(tc.path, bookContent)
			s.scans.hasTextLayer = tc.hasTextLayer
			launcher := s.newLauncher(t)
			out, err := launcher.CreateInBackground(t.Context(), "Physics", tc.path, tc.mode)
			if err != nil || out.State != StateStarted {
				t.Fatalf("background request = %+v, %v", out, err)
			}
			waitUntil(t, "the recognition ended", func() bool {
				isRunning, err := launcher.IsRunning(t.Context(), "Physics", tc.path)
				return err == nil && !isRunning
			})
			launcher.Close()
			if got := s.space.Vault.ListReads(); !slices.Equal(got, []string{tc.path}) {
				t.Errorf("file reads = %v, want one read", got)
			}
			if s.scans.closes != 1 {
				t.Errorf("document closes = %d, want one", s.scans.closes)
			}
			if tc.isSkipped {
				if s.model.getReadCount() != 0 || s.model.closes != 0 || len(s.queue.ListReports()) != 0 || len(s.space.Texts.ListPuts()) != 0 {
					t.Error("a skipped PDF opened the model, reported a task or created a version")
				}
				return
			}
			if s.model.getReadCount() != s.scans.pages || len(s.space.Texts.ListPuts()) != 1 || len(s.queue.ListReports()) == 0 {
				t.Error("the file was not recognized")
			}
		})
	}
}

func TestManualRecognitionAndTheAgentReadPDFsWithText(t *testing.T) {
	for _, start := range []func(*Launcher) error{
		func(l *Launcher) error { return l.StartFile(t.Context(), book) },
		func(l *Launcher) error { _, err := l.Create(t.Context(), "Physics", book); return err },
	} {
		s := newScene(t)
		s.scans.hasTextLayer = true
		launcher := s.newLauncher(t)
		if err := start(launcher); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, "the requested version is available", func() bool { return len(s.space.Texts.ListPuts()) == 1 })
		if got := s.model.getReadCount(); got != s.scans.pages {
			t.Errorf("pages read = %d, want %d", got, s.scans.pages)
		}
	}
}

func TestCreateStartsAFileOnceAndReturnsBeforeTheRunEnds(t *testing.T) {
	s := newScene(t)
	launcher := s.newLauncher(t)
	started, release := s.blockModel()

	out, err := launcher.Create(t.Context(), "Physics", book)

	if want := (Outcome{TaskID: bookTask, Path: book, State: "started"}); err != nil || out != want {
		t.Fatalf("Create = %+v, %v, want %+v", out, err, want)
	}
	<-started
	if isRunning, err := launcher.IsRunning(t.Context(), "Physics", book); err != nil || !isRunning {
		t.Errorf("IsRunning during the run = %v, %v, want true", isRunning, err)
	}
	if out, err := launcher.Create(t.Context(), "Physics", book); err != nil || out != (Outcome{TaskID: bookTask, Path: book, State: "running"}) {
		t.Errorf("Create during the run = %+v, %v, want it running", out, err)
	}
	if err := launcher.StartFile(t.Context(), book); !errors.Is(err, ErrAlreadyRecognizing) {
		t.Errorf("StartFile during the run = %v, want %v", err, ErrAlreadyRecognizing)
	}
	release()
	waitUntil(t, "the version is put", func() bool { return len(s.space.Texts.ListPuts()) == 1 })
}

func TestTheQueueDistinguishesTheWorkOfAPersonFromTheWorkOfThePlugin(t *testing.T) {
	for _, tc := range []struct {
		name          string
		start         func(l *Launcher) error
		isUserStarted bool
	}{
		{"Create", func(l *Launcher) error { _, err := l.Create(t.Context(), "Physics", book); return err }, true},
		{"StartFile", func(l *Launcher) error { return l.StartFile(t.Context(), book) }, true},
		{"CreateInBackground", func(l *Launcher) error {
			_, err := l.CreateInBackground(t.Context(), "Physics", book, settings.ModeAlways)
			return err
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			_, release := s.blockModel()

			if err := tc.start(s.newLauncher(t)); err != nil {
				t.Fatal(err)
			}
			if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].IsUserStarted != tc.isUserStarted {
				t.Errorf("the tasks are %+v, want one started by a person %v", tasks, tc.isUserStarted)
			}
			release()
			waitUntil(t, "the version is put", func() bool { return len(s.space.Texts.ListPuts()) == 1 })

			if works, _ := s.queue.ListWorks(); len(works) != 1 || works[0].IsUserStarted != tc.isUserStarted {
				t.Errorf("the works are %+v, want one started by a person %v", works, tc.isUserStarted)
			}
		})
	}
}

func TestCreateOfARecognizedFileReturnsItsVersionWithoutARun(t *testing.T) {
	s := newScene(t)
	version := domain.TextVersion{Path: book, PluginID: pluginID, Key: VersionKey}
	s.space.Texts.SetVersions(book, version.GetID(), version)

	out, err := s.newLauncher(t).Create(t.Context(), "Physics", book)

	if want := (Outcome{TaskID: bookTask, Path: book, State: "done", Version: string(version.GetID())}); err != nil || out != want {
		t.Errorf("Create = %+v, %v, want %+v", out, err, want)
	}
	if reads, reports := s.space.Vault.ListReads(), s.queue.ListReports(); len(reads) != 0 || len(reports) != 0 {
		t.Errorf("the request read %v and reported the tasks %+v, want neither", reads, reports)
	}
}

func TestCreateLooksForTheVersionInTheVaultOfTheRequest(t *testing.T) {
	s := newScene(t)
	version := domain.TextVersion{Path: book, PluginID: pluginID, Key: VersionKey}
	s.space.Texts.SetVersions(book, version.GetID(), version)
	s.chemistry.Vault.SetFile(book, bookContent)

	out, err := s.newLauncher(t).Create(t.Context(), "Chemistry", book)

	if want := (Outcome{TaskID: "recognize:Chemistry:" + book, Path: book, State: "started"}); err != nil || out != want {
		t.Errorf("Create in Chemistry = %+v, %v, want %+v", out, err, want)
	}
}

func TestCreateRejectsWhatIsNoFileOfTheVault(t *testing.T) {
	s := newScene(t)
	s.chemistry.Vault.SetFile("papers/titration.pdf", bookContent)
	launcher := s.newLauncher(t)

	if _, err := launcher.Create(t.Context(), "", book); !errors.Is(err, errNoVault) {
		t.Errorf("Create without a vault = %v, want %v", err, errNoVault)
	}
	if _, err := launcher.Create(t.Context(), "Physics", ""); err == nil || err.Error() != "path required" {
		t.Errorf("Create without a path = %v, want path required", err)
	}
	for _, path := range []string{"books/missing.pdf", "papers/titration.pdf"} {
		if _, err := launcher.Create(t.Context(), "Physics", path); !errors.Is(err, errNotFound) || !strings.Contains(err.Error(), path) {
			t.Errorf("Create of %s = %v, want %v with the path", path, err, errNotFound)
		}
	}
	if reports := s.queue.ListReports(); len(reports) != 0 {
		t.Errorf("the rejected requests reported the tasks %+v", reports)
	}
}

func TestAStartReturnsTheErrorOfTheHost(t *testing.T) {
	create := func(l *Launcher) error { _, err := l.Create(t.Context(), "Physics", book); return err }
	startFile := func(l *Launcher) error { return l.StartFile(t.Context(), book) }
	for _, tc := range []struct {
		name  string
		start func(l *Launcher) error
		fail  func(s *scene)
	}{
		{"Create of a file that cannot be looked up", create, func(s *scene) { s.space.Vault.SetError("StatFile", errBoom) }},
		{"Create of a file whose versions cannot be listed", create, func(s *scene) { s.space.Texts.SetError("ListVersions", errBoom) }},
		{"Create of a file whose task cannot be shown", create, func(s *scene) { s.queue.SetError("ReportTask", errBoom) }},
		{"StartFile without a shown vault", startFile, func(s *scene) { s.space.Vault.SetError("GetVault", errBoom) }},
		{"StartFile of a file that cannot be looked up", startFile, func(s *scene) { s.space.Vault.SetError("StatFile", errBoom) }},
		{"StartFile of a file whose task cannot be shown", startFile, func(s *scene) { s.queue.SetError("ReportTask", errBoom) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScene(t)
			tc.fail(s)

			if err := tc.start(s.newLauncher(t)); !errors.Is(err, errBoom) || errors.Is(err, errNotFound) {
				t.Errorf("the start returned %v, want %v", err, errBoom)
			}
			if works, _ := s.queue.ListWorks(); len(works) != 0 {
				t.Errorf("the failed start took the turns %+v", works)
			}
		})
	}
}

// failingRuns are recognitions that cannot tell whether one runs.
type failingRuns struct{ recognitions }

func (failingRuns) IsRunning(context.Context, domain.VaultID, string) (bool, error) {
	return false, errBoom
}

func TestCreateReturnsTheErrorOfAskingForARun(t *testing.T) {
	s := newScene(t)
	launcher := NewLauncher(failingRuns{recognitions: s.recognitions}, pluginID, func(context.Context, domain.VaultID, string) {})
	defer launcher.Close()

	if _, err := launcher.Create(t.Context(), "Physics", book); !errors.Is(err, errBoom) {
		t.Errorf("Create = %v, want %v", err, errBoom)
	}
}

func TestCloseCancelsTheRunsAndNothingStartsAfterIt(t *testing.T) {
	s := newScene(t)
	launcher := s.newLauncher(t)
	started, _ := s.blockModel()
	if err := launcher.StartFile(t.Context(), book); err != nil {
		t.Fatal(err)
	}
	<-started

	launcher.Close()

	s.checkNoTask(t)
	if puts := s.space.Texts.ListPuts(); len(puts) != 0 {
		t.Errorf("the canceled run put %+v", puts)
	}
	if err := launcher.StartFile(t.Context(), book); err == nil || err.Error() != "the plugin is stopping" {
		t.Errorf("StartFile after Close = %v, want the plugin is stopping", err)
	}
	if _, err := launcher.CreateInBackground(t.Context(), "Physics", book, settings.ModeAlways); err == nil {
		t.Error("CreateInBackground after Close started a run")
	}
}

func TestCancelStopsOnlyTheRunOfTheFile(t *testing.T) {
	s := newScene(t)
	launcher := s.newLauncher(t)
	started, _ := s.blockModel()
	if err := launcher.StartFile(t.Context(), book); err != nil {
		t.Fatal(err)
	}
	<-started

	launcher.Cancel("Physics", "books/other.pdf")
	launcher.Cancel("Chemistry", book)
	if isRunning, err := launcher.IsRunning(t.Context(), "Physics", book); err != nil || !isRunning {
		t.Errorf("IsRunning after the cancel of other files = %v, %v, want true", isRunning, err)
	}
	launcher.Cancel("Physics", book)

	waitUntil(t, "the task of the canceled run ended", func() bool { return len(s.queue.ListTasks()) == 0 })
}

func TestTheEndOfARunIsNotifiedOnceTheFileCanBeStarted(t *testing.T) {
	s := newScene(t)
	ended := make(chan string, 1)
	launcher := NewLauncher(s.recognitions, pluginID, func(ctx context.Context, vault domain.VaultID, path string) {
		if isRunning, err := s.recognitions.IsRunning(ctx, vault, path); err != nil || isRunning {
			t.Errorf("IsRunning at the end of the run = %v, %v, want false", isRunning, err)
		}
		ended <- string(vault) + " " + path
	})

	if err := launcher.StartFile(t.Context(), book); err != nil {
		t.Fatal(err)
	}
	launcher.Close()

	if got := []string{<-ended}; !slices.Equal(got, []string{"Physics " + book}) {
		t.Errorf("the end notified is %q, want that of the run", got)
	}
}

func TestGetShownVaultIDReturnsTheVaultTheHostShows(t *testing.T) {
	if shown, err := newScene(t).newLauncher(t).GetShownVaultID(t.Context()); shown != "Physics" || err != nil {
		t.Errorf("GetShownVaultID = %q, %v, want Physics", shown, err)
	}
}
