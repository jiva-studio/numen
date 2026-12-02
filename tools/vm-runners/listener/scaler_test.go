package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

func TestGetTargetCount(t *testing.T) {
	cases := []struct{ assigned, running, max, want int }{
		{0, 0, 2, 0},
		{1, 0, 2, 1},
		{5, 0, 2, 2},
		{5, 2, 2, 0},
		{1, 3, 2, 0},
		{3, 1, 4, 2},
	}
	for _, c := range cases {
		if got := getTargetCount(c.assigned, c.running, c.max); got != c.want {
			t.Errorf("assigned %d running %d max %d: got %d, want %d", c.assigned, c.running, c.max, got, c.want)
		}
	}
}

func TestWindowsLauncherReadsAndRemovesTheConfiguration(t *testing.T) {
	script := WindowsGuest{RunnerDir: `C:\actions-runner`, Home: `C:\Users\admin`, User: "admin"}.getLauncherScript()
	for _, want := range []string{
		`ACTIONS_RUNNER_INPUT_JITCONFIG`,
		`Remove-Item -Force 'C:\Users\admin\jit.txt'`,
		`& 'C:\actions-runner\run.cmd'`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("the launcher lacks %q:\n%s", want, script)
		}
	}
}

type fakeScalerBackend struct {
	mu           sync.Mutex
	findImage    string
	findErr      error
	createErr    error
	destroyErr   error
	foundPrefix  string
	createdImage string
	destroyed    []string
	onCreate     func()
}

func (b *fakeScalerBackend) FindImage(_ context.Context, prefix string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.foundPrefix = prefix
	return b.findImage, b.findErr
}

func (b *fakeScalerBackend) CreateInstance(_ context.Context, image, name string) (Instance, error) {
	b.mu.Lock()
	b.createdImage = image
	hook := b.onCreate
	err := b.createErr
	b.mu.Unlock()
	if hook != nil {
		hook()
	}
	return Instance{Name: name, Host: "10.0.0.5"}, err
}

func (b *fakeScalerBackend) RunCommand(context.Context, Instance, string, string) (string, error) {
	return "", nil
}

func (b *fakeScalerBackend) DestroyInstance(_ context.Context, instance Instance) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.destroyed = append(b.destroyed, instance.Name)
	return b.destroyErr
}

func (b *fakeScalerBackend) DestroyLeftovers(context.Context, string) error {
	return nil
}

func TestNewRunnerNameUsesPrefixAndHexSuffix(t *testing.T) {
	first := newRunnerName("numen-job-")
	second := newRunnerName("numen-job-")
	if !strings.HasPrefix(first, "numen-job-") || len(first) != len("numen-job-")+12 {
		t.Errorf("unexpected runner name: %q", first)
	}
	if first == second {
		t.Errorf("expected distinct runner names, both were %q", first)
	}
}

func TestScalerJobHooksReturnNil(t *testing.T) {
	s := &Scaler{}
	if err := s.HandleJobStarted(t.Context(), nil); err != nil {
		t.Errorf("HandleJobStarted returned %v", err)
	}
	if err := s.HandleJobCompleted(t.Context(), nil); err != nil {
		t.Errorf("HandleJobCompleted returned %v", err)
	}
}

func TestScalerHandleDesiredRunnerCountCleansUpOnErrors(t *testing.T) {
	t.Run("find image failure", func(t *testing.T) {
		var logBuf bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logBuf, nil))
		backend := &fakeScalerBackend{findErr: errors.New("no image")}
		jobs, stopJobs := context.WithCancel(t.Context())
		s := &Scaler{
			MaxRunners:  2,
			ImagePrefix: "golden-",
			Backend:     backend,
			Logger:      logger,
			NamePrefix:  "job-",
			Jobs:        jobs,
			StopJobs:    stopJobs,
			active:      map[string]Instance{},
		}
		if _, err := s.HandleDesiredRunnerCount(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		s.Shutdown()
		if jobs.Err() == nil {
			t.Error("Shutdown did not cancel Jobs context")
		}
		if backend.foundPrefix != "golden-" || backend.createdImage != "" || len(s.active) != 0 {
			t.Errorf("unexpected state: prefix=%q created=%q active=%d", backend.foundPrefix, backend.createdImage, len(s.active))
		}
		if !strings.Contains(logBuf.String(), "find the image") {
			t.Errorf("logs = %q, want find the image error", logBuf.String())
		}
	})

	t.Run("create failure still destroys instance and logs errors", func(t *testing.T) {
		var logBuf bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logBuf, nil))
		started := make(chan struct{})
		release := make(chan struct{})
		backend := &fakeScalerBackend{
			findImage:  "golden-2026",
			createErr:  errors.New("boot timeout"),
			destroyErr: errors.New("already removed"),
			onCreate: func() {
				close(started)
				<-release
			},
		}
		jobs, stopJobs := context.WithCancel(t.Context())
		s := &Scaler{
			MaxRunners:  1,
			ImagePrefix: "golden-",
			Backend:     backend,
			Logger:      logger,
			NamePrefix:  "job-",
			Jobs:        jobs,
			StopJobs:    stopJobs,
			active:      map[string]Instance{},
		}
		got, err := s.HandleDesiredRunnerCount(t.Context(), 3)
		if err != nil {
			t.Fatal(err)
		}
		if got != 1 {
			t.Errorf("HandleDesiredRunnerCount() = %d, want 1", got)
		}
		<-started
		// Calling while the runner is active must see len(s.active)==1 and not start a second runner.
		gotWhileActive, err := s.HandleDesiredRunnerCount(t.Context(), 3)
		if err != nil {
			t.Fatal(err)
		}
		if gotWhileActive != 1 {
			t.Errorf("HandleDesiredRunnerCount() while active = %d, want 1", gotWhileActive)
		}
		close(release)
		s.Shutdown()
		if backend.createdImage != "golden-2026" || len(backend.destroyed) != 1 || len(s.active) != 0 {
			t.Errorf("unexpected state: created=%q destroyed=%v active=%d", backend.createdImage, backend.destroyed, len(s.active))
		}
		// Verify mutex was unlocked on goroutine exit by calling HandleDesiredRunnerCount again.
		if after, err := s.HandleDesiredRunnerCount(t.Context(), 0); err != nil || after != 0 {
			t.Errorf("HandleDesiredRunnerCount(0) after shutdown = (%d, %v), want (0, nil)", after, err)
		}
		logs := logBuf.String()
		if !strings.Contains(logs, "create the instance") {
			t.Errorf("logs = %q, want create the instance error", logs)
		}
		if !strings.Contains(logs, "destroy the instance") {
			t.Errorf("logs = %q, want destroy the instance warning", logs)
		}
	})

	t.Run("successful destroy does not log destroy warning", func(t *testing.T) {
		var logBuf bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logBuf, nil))
		backend := &fakeScalerBackend{
			findImage: "golden-2026",
			createErr: errors.New("boot timeout"),
		}
		jobs, stopJobs := context.WithCancel(t.Context())
		s := &Scaler{
			MaxRunners:  1,
			ImagePrefix: "golden-",
			Backend:     backend,
			Logger:      logger,
			NamePrefix:  "job-",
			Jobs:        jobs,
			StopJobs:    stopJobs,
			active:      map[string]Instance{},
		}
		if _, err := s.HandleDesiredRunnerCount(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
		s.Shutdown()
		if strings.Contains(logBuf.String(), "destroy the instance") {
			t.Errorf("logs = %q, did not expect destroy warning when DestroyInstance succeeds", logBuf.String())
		}
	})
}
