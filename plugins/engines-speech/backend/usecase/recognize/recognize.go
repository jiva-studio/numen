// Package recognize runs one transcription: it recognizes the speech of a recording, writes the transcript into the
// plugin's own folder of the vault's store in the common format of text versions, and records it with the host as a
// version of kind "transcript", which grows as the transcript is written.
package recognize

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

var errChanged = errors.New("the recording changed while it waited for its turn")

// Deps are what a transcription needs.
type Deps struct {
	Files         Files
	GetVault      func(domain.VaultID) Vault
	Queue         host.Queue
	Format        Format
	Models        Models
	OpenRecording OpenRecording
	Tasks         Tasks
	// WaitForDictations returns once no dictation runs.
	WaitForDictations func(ctx context.Context) error
	// LockContent waits until no other run writes the transcript of the key in the vault.
	LockContent func(ctx context.Context, vault domain.VaultID, key string, notifyWaiting func()) (unlock func(), err error)
}

// Recognition runs the transcriptions, one at a time through the queue of the host.
type Recognition struct {
	deps Deps
	// reading holds the one turn to read a recording for its hash: a vault can start thousands of runs at once.
	reading chan struct{}
}

// New returns the transcriptions over the dependencies.
func New(deps Deps) *Recognition { return &Recognition{deps: deps, reading: make(chan struct{}, 1)} }

// Transcribe runs the job to its end. It goes on from what an earlier run of the job stored.
func (r *Recognition) Transcribe(ctx context.Context, job ports.Job) error {
	fileHash, err := r.readHash(ctx, job)
	if err != nil {
		return err
	}
	vault := r.deps.GetVault(job.Vault)
	w := &work{
		job: job, fileHash: fileHash, texts: vault.Texts, tasks: r.deps.Tasks, turn: nil, length: 0,
		store: transcripts{folder: vault.Folder, format: r.deps.Format, key: fileHash + "-" + job.Spoken.Tag},
	}
	unlock, err := r.deps.LockContent(ctx, job.Vault, w.store.key, func() { r.deps.Tasks.ShowQueued(ctx, job) })
	if err != nil {
		return err
	}
	defer unlock()
	isWhole, err := w.store.hasWhole(ctx)
	if err != nil {
		return err
	}
	if isWhole {
		return w.recordWhole(ctx)
	}
	if isSkipped, err := w.settleFailure(ctx); err != nil || isSkipped {
		return err
	}
	return r.transcribeInTurn(ctx, w)
}

// readHash returns the hash of the recording and keeps none of its bytes: the run may wait for hours.
func (r *Recognition) readHash(ctx context.Context, job ports.Job) (string, error) {
	select {
	case r.reading <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-r.reading }()
	raw, err := r.deps.Files.ReadFile(ctx, job.Vault, job.Path)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", job.Path, err)
	}
	return domain.HashContent(raw), nil
}

func (r *Recognition) transcribeInTurn(ctx context.Context, w *work) (err error) {
	if isDone, err := w.hasTranscript(ctx); err != nil || isDone {
		return err
	}
	// The download holds no turn, so other work runs meanwhile.
	r.deps.Tasks.ShowDownload(ctx, w.job)
	if err := r.deps.Models.Wait(ctx, w.job.Spoken); err != nil {
		return errors.Join(ports.ErrNoModel, err)
	}
	if err := r.takeTurn(ctx, w); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, w.turn.Release()) }()
	// Another plugin may have transcribed the recording while this run waited.
	if isDone, err := w.hasTranscript(ctx); err != nil || isDone {
		return err
	}
	raw, err := r.deps.Files.ReadFile(ctx, w.job.Vault, w.job.Path)
	if err != nil {
		return fmt.Errorf("read %s: %w", w.job.Path, err)
	}
	if domain.HashContent(raw) != w.fileHash {
		return fmt.Errorf("%s: %w", w.job.Path, errChanged)
	}
	model, endUse, err := r.deps.Models.Use(ctx, w.job.Spoken)
	if err != nil {
		return fmt.Errorf("open the speech model: %w", err)
	}
	defer endUse()
	if err := r.recognize(ctx, w, model, raw); err != nil {
		return w.keepFailure(ctx, err)
	}
	if err := w.store.writeWhole(ctx); err != nil {
		return err
	}
	return w.recordWhole(ctx)
}

func (r *Recognition) recognize(ctx context.Context, w *work, model ports.Recognizer, raw []byte) (err error) {
	from, err := w.store.readProgress(ctx)
	if err != nil {
		return err
	}
	recording, err := r.deps.OpenRecording(raw)
	if err != nil {
		return fmt.Errorf("%s cannot be opened: %w", w.job.Path, err)
	}
	file, err := model.OpenFile(w.job.Spoken.Code)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	w.length = recording.GetDuration()
	w.tasks.ShowProgress(ctx, w.job, from, w.length)
	hearing := &hearing{
		path: w.job.Path, file: file, start: from, cues: nil, reached: from, count: 0,
		waitForDictations: r.deps.WaitForDictations, storeBatch: w.storeBatch,
		yieldTurn: func(ctx context.Context) error { return r.yieldTurn(ctx, w) },
	}
	return hearing.hear(ctx, recording)
}

func (r *Recognition) takeTurn(ctx context.Context, w *work) error {
	turn, err := r.deps.Queue.EnqueueWork(ctx, host.Work{
		IsUserStarted: w.job.Origin != ports.Automatic, NotifyWaiting: func() { r.deps.Tasks.ShowQueued(ctx, w.job) },
	})
	if err != nil {
		return err
	}
	w.turn = turn
	return nil
}

// yieldTurn lets the work that waits for the queue run first.
func (r *Recognition) yieldTurn(ctx context.Context, w *work) error {
	select {
	case <-w.turn.WatchWaiting():
	default:
		return nil
	}
	if err := w.turn.Release(); err != nil {
		return err
	}
	return r.takeTurn(ctx, w)
}
