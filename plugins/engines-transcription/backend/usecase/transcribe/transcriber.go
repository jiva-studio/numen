// Package transcribe transcribes the recordings a user requests, writes the transcripts into the
// plugin's own folder of the vault's store in the common format of text versions, and records each
// with the host as a version of kind "transcript".
package transcribe

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// PluginID is the identity the manifest gives the plugin.
const PluginID = "md.numen.engines.transcription"

const (
	taskTranscribing = "Transcribing a recording"
	taskWaiting      = "Waiting for the models"
	taskLoading      = "Loading the models"
)

// batchSize is how many speech segments are transcribed before the transcript is
// persisted and published as the current version.
const batchSize = 16

// Transcriber transcribes the recordings requested by the user, one at a time through the core's queue,
// and reports each as a task and as a timed text version that grows as the transcript is written.
type Transcriber struct {
	files         Files
	report        func(what string, err error)
	runs          Runs
	shutdown      Shutdown
	tasks         Tasks
	transcription *transcription
	notifyRunEnd  func(ctx context.Context, vault domain.VaultID, path string)
}

// Host is what the transcriber works through: the files of the vaults, the plugin's folder in the store of each
// vault, the text versions of each vault, the queue the transcriptions run in, the format of the files they write, and the runs they are counted in.
// NotifyRunEnd, when set, is called in the goroutine of each run after another run can claim the recording, and Close waits for it.
type Host struct {
	Files        Files
	GetFolder    func(domain.VaultID) Folder
	GetTexts     func(domain.VaultID) host.TextVersions
	Queue        host.Queue
	Format       TextFormat
	Runs         RunSet
	NotifyRunEnd func(ctx context.Context, vault domain.VaultID, path string)
}

// NewTranscriber is the transcriber over what the host gives the plugin. report receives the
// failures of the background work.
func NewTranscriber(h Host, engines Engines, report func(what string, err error)) *Transcriber {
	return &Transcriber{
		files: h.Files, report: report, runs: h.Runs.Runs, shutdown: h.Runs.Shutdown, tasks: h.Runs.Tasks,
		transcription: &transcription{getFolder: h.GetFolder, getTexts: h.GetTexts, queue: h.Queue, engines: engines, format: h.Format, report: report, tasks: h.Runs.Tasks},
		notifyRunEnd:  h.NotifyRunEnd,
	}
}

// Close stops every transcription and waits for them. A transcription requested after Close is not
// started.
func (t *Transcriber) Close() {
	t.shutdown.Close()
}

func getTaskID(vault domain.VaultID, path string) string {
	return "transcription:" + string(vault) + ":" + path
}

var (
	// ErrAlreadyTranscribing is returned for a recording another run is transcribing.
	ErrAlreadyTranscribing = errors.New("the recording is already being transcribed")
	// errClosed is returned for a transcription requested after Close.
	errClosed = errors.New("the transcriber is closed")
)

// readRecording returns the bytes of the recording a run transcribes.
type readRecording func(ctx context.Context) ([]byte, error)

// Start claims the recording and transcribes it in the background, and returns false when a run
// already has it. The recording is read in the background as well, and a failed read fails the
// task. Close cancels the transcription and waits for it. The recording stops counting as running
// before its task is reported as ended.
func (t *Transcriber) Start(ctx context.Context, vault domain.VaultID, path string) (bool, error) {
	return t.start(ctx, vault, path, true, modelSelection{id: "", open: nil})
}

// StartWithModel starts a transcription with the selected model for this run.
func (t *Transcriber) StartWithModel(ctx context.Context, vault domain.VaultID, path, modelID string, open OpenModel) (bool, error) {
	return t.start(ctx, vault, path, true, modelSelection{id: modelID, open: open})
}

// StartInBackground starts the transcription as Start does, as work the plugin started on its own,
// which waits behind the work people asked for.
func (t *Transcriber) StartInBackground(ctx context.Context, vault domain.VaultID, path string) (bool, error) {
	return t.start(ctx, vault, path, false, modelSelection{id: "", open: nil})
}

func (t *Transcriber) start(ctx context.Context, vault domain.VaultID, path string, isUserStarted bool, selected modelSelection) (bool, error) {
	claimed, err := t.getClaimVault(ctx, vault)
	if err != nil {
		return false, err
	}
	key, isClaimed := t.runs.Claim(claimed, path)
	if !isClaimed {
		if t.shutdown.IsClosed() {
			return false, errClosed
		}
		return false, nil
	}
	taskID := getTaskID(claimed, path)
	clearMark := t.tasks.MarkBackground(taskID, !isUserStarted)
	if err := t.transcription.reportStart(ctx, claimed, path); err != nil {
		clearMark()
		t.clearRunning(key)
		return false, err
	}
	go func() {
		defer clearMark()
		// Run reports a failure as the task's error.
		if err := t.runTranscription(context.WithoutCancel(ctx), key, claimed, path, selected, func(ctx context.Context) ([]byte, error) {
			return t.files.ReadFile(ctx, claimed, path)
		}); err != nil && !errors.Is(err, context.Canceled) {
			t.report("transcribe "+path, err)
		}
	}()
	return true, nil
}

func (t *Transcriber) runTranscription(ctx context.Context, key string, vault domain.VaultID, path string, selected modelSelection, read readRecording) error {
	defer t.runs.EndRun()
	if t.notifyRunEnd != nil {
		defer t.notifyRunEnd(ctx, vault, path)
	}
	release := sync.OnceFunc(func() { t.runs.Release(key) })
	defer release()
	ctx, cancel := t.shutdown.CancelOnClose(ctx)
	defer cancel()

	if err := t.transcription.reportStart(ctx, vault, path); err != nil {
		return err
	}
	return t.transcription.transcribe(ctx, vault, path, selected, read, release)
}

func (t *transcription) reportStart(ctx context.Context, vault domain.VaultID, path string) error {
	return t.queue.ReportTask(ctx, host.Task{
		ID: getTaskID(vault, path), Title: taskTranscribing, Detail: path, IsUserStarted: !t.tasks.IsBackground(getTaskID(vault, path)),
		CompletedCount: 0, TotalCount: 0, Unit: host.UnitThings, FailureReason: "",
	})
}

func (t *Transcriber) isRunning(vault domain.VaultID, path string) bool {
	return t.runs.IsRunning(vault, path)
}

func (t *Transcriber) getClaimVault(ctx context.Context, vault domain.VaultID) (domain.VaultID, error) {
	resolver, isResolver := t.files.(activeVaultProvider)
	if vault != "" || !isResolver {
		return vault, nil
	}
	shown, err := resolver.GetActiveVaultID(ctx)
	if err != nil {
		return "", fmt.Errorf("get the shown vault: %w", err)
	}
	return shown, nil
}

func (t *Transcriber) clearRunning(key string) {
	t.runs.Release(key)
	t.runs.EndRun()
}
