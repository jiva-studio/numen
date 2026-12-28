package transcribe

import (
	"context"
	"sync"
)

// ShownVaultResume resumes the transcriptions of the vault the host shows, once for the plugin: no event tells that a
// vault opened.
type ShownVaultResume struct {
	resume func(ctx context.Context) error
	report func(what string, err error)
	once   sync.Once
	wg     sync.WaitGroup
}

// NewShownVaultResume returns the resume over the transcriber.
func NewShownVaultResume(transcriber *Transcriber) *ShownVaultResume {
	return &ShownVaultResume{
		resume: transcriber.resumeShownVault, report: transcriber.deps.Report, once: sync.Once{}, wg: sync.WaitGroup{},
	}
}

// Start resumes the transcriptions in the background. Each later call does nothing.
func (s *ShownVaultResume) Start(ctx context.Context) {
	s.once.Do(func() {
		s.wg.Go(func() {
			if err := s.resume(ctx); err != nil && ctx.Err() == nil {
				s.report("resume the transcriptions", err)
			}
		})
	})
}

// Wait returns once the transcriptions are started.
func (s *ShownVaultResume) Wait() { s.wg.Wait() }

func (t *Transcriber) resumeShownVault(ctx context.Context) error {
	vault, err := t.deps.Files.GetShownVaultID(ctx)
	if err != nil {
		return err
	}
	return t.Resume(ctx, vault)
}
