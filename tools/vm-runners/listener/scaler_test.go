package main

import (
	"context"
	"errors"
	"io"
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
}

func (b *fakeScalerBackend) FindImage(_ context.Context, prefix string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.foundPrefix = prefix
	return b.findImage, b.findErr
}

func (b *fakeScalerBackend) CreateInstance(_ context.Context, image, name string) (Instance, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.createdImage = image
	return Instance{Name: name, Host: "10.0.0.5"}, b.createErr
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
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("find image failure", func(t *testing.T) {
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
		if backend.foundPrefix != "golden-" || backend.createdImage != "" || len(s.active) != 0 {
			t.Errorf("unexpected state: prefix=%q created=%q active=%d", backend.foundPrefix, backend.createdImage, len(s.active))
		}
	})

	t.Run("create failure still destroys instance", func(t *testing.T) {
		backend := &fakeScalerBackend{
			findImage:  "golden-2026",
			createErr:  errors.New("boot timeout"),
			destroyErr: errors.New("already removed"),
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
		if _, err := s.HandleDesiredRunnerCount(t.Context(), 3); err != nil {
			t.Fatal(err)
		}
		s.Shutdown()
		if backend.createdImage != "golden-2026" || len(backend.destroyed) != 1 || len(s.active) != 0 {
			t.Errorf("unexpected state: created=%q destroyed=%v active=%d", backend.createdImage, backend.destroyed, len(s.active))
		}
	})
}
