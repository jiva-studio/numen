package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/actions/scaleset"
	"github.com/actions/scaleset/listener"
)

type Scaler struct {
	Client        *scaleset.Client
	Session       listener.Client
	ScaleSetID    int
	MaxRunners    int
	Image         string
	ImagePrefix   string
	Backend       Backend
	Guest         Guest
	RunnerTimeout time.Duration
	Logger        *slog.Logger

	mutex    sync.Mutex
	active   map[string]Instance
	sequence atomic.Int64
	group    sync.WaitGroup
}

var _ listener.Scaler = (*Scaler)(nil)

func getTargetCount(assigned, running, max int) int {
	wanted := min(assigned, max)
	return max0(wanted - running)
}

func max0(value int) int {
	if value < 0 {
		return 0
	}
	return value
}

func (s *Scaler) Scale(ctx context.Context, msg *scaleset.RunnerScaleSetMessage) error {
	if msg == nil {
		return nil
	}
	if len(msg.JobAvailableMessages) > 0 {
		ids := make([]int64, 0, len(msg.JobAvailableMessages))
		for _, job := range msg.JobAvailableMessages {
			ids = append(ids, job.RunnerRequestID)
		}
		if _, err := s.Session.AcquireJobs(ctx, ids); err != nil {
			return fmt.Errorf("acquire jobs: %w", err)
		}
	}
	if msg.Statistics == nil {
		return nil
	}
	s.mutex.Lock()
	running := len(s.active)
	s.mutex.Unlock()
	for range getTargetCount(msg.Statistics.TotalAssignedJobs, running, s.MaxRunners) {
		name := fmt.Sprintf("numen-job-%d-%d", time.Now().Unix(), s.sequence.Add(1))
		s.mutex.Lock()
		s.active[name] = Instance{Name: name}
		s.mutex.Unlock()
		s.group.Add(1)
		go func() {
			defer s.group.Done()
			s.runJob(context.WithoutCancel(ctx), name)
		}()
	}
	return nil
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
	logger.Info("runner ended")
}

func (s *Scaler) Shutdown(ctx context.Context) {
	s.group.Wait()
}
