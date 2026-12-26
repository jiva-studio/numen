package windowsession

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestUnwatchedVaultReportsFailureAndLifecycle(t *testing.T) {
	problem := errors.New("watch unavailable")
	events := make(chan string, 3)
	tasks := &taskList{}
	diag := NewDiagnostics(io.Discard, tasks)
	runner := NewPassRunner(PassRunnerConfig{
		Failures: &Runtime{}, Diag: diag,
		NewSession: func(domain.Vault) IndexSession {
			return IndexSession{Run: func(context.Context, bool, ReadNotes) {}}
		},
		Reporter: NewChangeReporter(&changeLog{}, nil, nil, diag),
		Passes: VaultPassesFunc(func(context.Context, domain.Vault, bool, Reporters) StartedPasses {
			return StartedPasses{Unwatched: problem, Run: func(context.Context) {}}
		}),
		Report: func(_ domain.Vault, event string, err error) {
			if event == "Vault watch unavailable" && !errors.Is(err, problem) {
				t.Errorf("watch error = %v", err)
			}
			events <- event
		},
	})
	run := runner.build(t.Context(), garden(), false, runner.newSession(garden()))
	run.cancel()
	run.wait()
	for _, want := range []string{"Vault watch unavailable", "Vault opened", "Vault closed"} {
		if got := <-events; got != want {
			t.Errorf("event = %q, want %q", got, want)
		}
	}
}

func TestFoldersLeftUnwatchedReachTheWindowOnce(t *testing.T) {
	problem := errors.New("no watches left")
	unwatched := make(chan error, 1)
	unwatched <- problem
	events := make(chan string, 8)
	diag := NewDiagnostics(io.Discard, &taskList{})
	runtime, changes := &Runtime{}, &changeLog{}
	runner := NewPassRunner(PassRunnerConfig{
		Failures: runtime, Diag: diag,
		NewSession: func(domain.Vault) IndexSession {
			return IndexSession{Run: func(context.Context, bool, ReadNotes) {}}
		},
		Reporter: NewChangeReporter(changes, nil, nil, diag),
		Passes: VaultPassesFunc(func(context.Context, domain.Vault, bool, Reporters) StartedPasses {
			return StartedPasses{UnwatchedFolders: unwatched, Run: func(ctx context.Context) { <-ctx.Done() }}
		}),
		Report: func(_ domain.Vault, event string, _ error) { events <- event },
	})

	run := runner.build(t.Context(), garden(), false, runner.newSession(garden()))
	for _, want := range []string{"Vault watch incomplete", "Vault opened"} {
		if got := <-events; got != want {
			t.Errorf("event = %q, want %q", got, want)
		}
	}

	if got := runtime.GetWatchError(); got != problem.Error() {
		t.Errorf("watch error = %q, want %q", got, problem)
	}
	run.cancel()
	run.wait()
}

// A folder made after the vault was opened can be the first without a watch.
func TestAFolderLeftUnwatchedLaterMakesTheWindowReadTheVaultState(t *testing.T) {
	unwatched := make(chan error, 1)
	events := make(chan string, 8)
	diag := NewDiagnostics(io.Discard, &taskList{})
	runtime, changes := &Runtime{}, &changeLog{}
	runner := NewPassRunner(PassRunnerConfig{
		Failures: runtime, Diag: diag,
		NewSession: func(domain.Vault) IndexSession {
			return IndexSession{Run: func(context.Context, bool, ReadNotes) {}}
		},
		Reporter: NewChangeReporter(changes, nil, nil, diag),
		Passes: VaultPassesFunc(func(context.Context, domain.Vault, bool, Reporters) StartedPasses {
			return StartedPasses{UnwatchedFolders: unwatched, Run: func(ctx context.Context) { <-ctx.Done() }}
		}),
		Report: func(_ domain.Vault, event string, _ error) { events <- event },
	})
	run := runner.build(t.Context(), garden(), false, runner.newSession(garden()))
	<-events

	unwatched <- errors.New("no watches left")

	if got := <-events; got != "Vault watch incomplete" {
		t.Errorf("event = %q", got)
	}
	run.cancel()
	run.wait()
	if got := changes.all(); len(got) != 1 || !got[0].ShouldReload {
		t.Errorf("changes = %+v, want one that reads everything again", got)
	}
}
