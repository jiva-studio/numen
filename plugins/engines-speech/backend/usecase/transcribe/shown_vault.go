package transcribe

import (
	"context"
	"sync"
)

// ShownVaultResume resumes the transcriptions of the vault the host shows, once for the plugin: no event tells that a
// vault opened.
type ShownVaultResume struct {
	transcriber *Transcriber
	once        sync.Once
	wg          sync.WaitGroup
}

// NewShownVaultResume returns the resume over the transcriber.
func NewShownVaultResume(transcriber *Transcriber) *ShownVaultResume {
	return &ShownVaultResume{transcriber: transcriber, once: sync.Once{}, wg: sync.WaitGroup{}}
}

// Start resumes the transcriptions in the background. Each later call does nothing.
func (s *ShownVaultResume) Start(ctx context.Context) {
	s.once.Do(func() { s.wg.Go(func() { s.resume(ctx) }) })
}

// Wait returns once the transcriptions are started.
func (s *ShownVaultResume) Wait() { s.wg.Wait() }

func (s *ShownVaultResume) resume(ctx context.Context) {
	vault, err := s.transcriber.deps.Files.GetShownVaultID(ctx)
	if err == nil {
		err = s.transcriber.Resume(ctx, vault)
	}
	if err != nil && ctx.Err() == nil {
		s.transcriber.deps.Report("resume the transcriptions", err)
	}
}
