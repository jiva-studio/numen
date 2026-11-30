package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"sync"
	"time"

	"github.com/actions/scaleset"
	"github.com/actions/scaleset/listener"
)

type Scaler struct {
	Client        *scaleset.Client
	ScaleSetID    int
	MaxRunners    int
	Image         string
	ImagePrefix   string
	Backend       Backend
	Guest         Guest
	RunnerTimeout time.Duration
	Logger        *slog.Logger
	NamePrefix    string
	Recorder      *Recorder
	Jobs          context.Context
	StopJobs      context.CancelFunc

	mutex  sync.Mutex
	active map[string]Instance
	group  sync.WaitGroup
}

var _ listener.Scaler = (*Scaler)(nil)

func getTargetCount(assigned, running, limit int) int {
	return max(0, min(assigned, limit)-running)
}

func (s *Scaler) HandleJobStarted(context.Context, *scaleset.JobStarted) error { return nil }

func (s *Scaler) HandleJobCompleted(context.Context, *scaleset.JobCompleted) error { return nil }

func (s *Scaler) HandleDesiredRunnerCount(_ context.Context, count int) (int, error) {
	s.mutex.Lock()
	running := len(s.active)
	s.mutex.Unlock()
	for range getTargetCount(count, running, s.MaxRunners) {
		name := newRunnerName(s.NamePrefix)
		s.mutex.Lock()
		s.active[name] = Instance{Name: name}
		s.mutex.Unlock()
		s.group.Add(1)
		go func() {
			defer s.group.Done()
			s.runJob(s.Jobs, name)
		}()
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return len(s.active), nil
}

func (s *Scaler) runJob(ctx context.Context, name string) {
	logger := s.Logger.With("runner", name)
	defer func() {
		s.mutex.Lock()
		delete(s.active, name)
		s.mutex.Unlock()
	}()
	image := s.Image
	if image == "" {
		found, err := s.Backend.FindImage(ctx, s.ImagePrefix)
		if err != nil {
			logger.Error("find the image", "error", err)
			return
		}
		image = found
	}
	instance, err := s.Backend.CreateInstance(ctx, image, name)
	defer func() {
		if err := s.Backend.DestroyInstance(context.WithoutCancel(ctx), instance); err != nil {
			logger.Warn("destroy the instance", "error", err)
		}
	}()
	if err != nil {
		logger.Error("create the instance", "error", err)
		return
	}
	logger.Info("instance ready", "image", image, "host", instance.Host)
	if s.Recorder != nil {
		s.Recorder.Add(instance)
		defer s.Recorder.Remove(instance)
	}
	jit, err := s.Client.GenerateJitRunnerConfig(ctx, &scaleset.RunnerScaleSetJitRunnerSetting{Name: name}, s.ScaleSetID)
	if err != nil {
		logger.Error("generate the runner configuration", "error", err)
		return
	}
	if err := s.Guest.StartRunner(ctx, s.Backend, instance, jit.EncodedJITConfig); err != nil {
		logger.Error("start the runner", "error", err)
		_ = s.Client.RemoveRunner(ctx, int64(jit.Runner.ID))
		return
	}
	if err := waitForRunnerEnd(ctx, s.Guest, s.Backend, instance, s.RunnerTimeout); err != nil {
		logger.Error("wait for the runner", "error", err)
		_ = s.Client.RemoveRunner(ctx, int64(jit.Runner.ID))
		return
	}
	logger.Info("runner ended", "log", s.Guest.ReadRunnerLog(context.WithoutCancel(ctx), s.Backend, instance))
}

func (s *Scaler) Shutdown() {
	s.StopJobs()
	s.group.Wait()
}

func newRunnerName(prefix string) string {
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	return prefix + hex.EncodeToString(suffix)
}
