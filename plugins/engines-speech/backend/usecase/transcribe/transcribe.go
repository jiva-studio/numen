// Package transcribe recognizes the speech of the recordings of a vault on this device, writes each transcript into the
// plugin's own folder of the vault's store in the common format of text versions, and records it with the host as a
// version of kind "transcript".
package transcribe

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/recording"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
)

const (
	taskTranscribing = "Transcribing a recording"
	taskWaiting      = "Waiting for the speech model"
)

var (
	// ErrCannotStart is a recording this plugin cannot transcribe now: its format, its language, or a missing model.
	ErrCannotStart = errors.New("the recording cannot be transcribed on this device now")
	// ErrAlreadyTranscribing is a recording another run is transcribing.
	ErrAlreadyTranscribing = errors.New("the recording is already being transcribed")

	errNoVault     = errors.New("the call names no vault")
	errNoRecording = errors.New("the file is not a " + recording.JoinFormatNames() + " recording")
	errClosed      = errors.New("the plugin is closing")
)

// State is what a start did for a recording.
type State int

const (
	// StateStarted is a transcription the start began.
	StateStarted State = iota + 1
	// StateRunning is a transcription that was running already.
	StateRunning
	// StateDone is a recording with a whole transcript of any plugin.
	StateDone
)

// Outcome is what Create did for a recording. Version is the version that is read, with StateDone.
type Outcome struct {
	TaskID  string
	Path    string
	State   State
	Version domain.TextVersionID
}

// origin is why a run began.
type origin int

const (
	// byPerson is a run a person or the agent asked for.
	byPerson origin = iota + 1
	// resumed is a run asked for in an earlier process of the plugin.
	resumed
	// automatic is a run the plugin started on its own.
	automatic
)

// run is one transcription of one recording.
type run struct {
	vault  domain.VaultID
	path   string
	spoken language.Language
	origin origin
	// retry is called where an automatic run ends with nothing decided about the recording.
	retry func()
}

func (r run) getTaskID() string { return getTaskID(r.vault, r.path) }

func getTaskID(vault domain.VaultID, path string) string {
	return "speech-transcription:" + string(vault) + ":" + path
}

// Transcriber transcribes the recordings, one at a time through the queue of the host, and reports each as a task and
// as a text version that grows as the transcript is written.
type Transcriber struct {
	deps     Deps
	runs     *registry
	requests *requests
}

// New returns the transcriptions over the dependencies.
func New(deps Deps) *Transcriber {
	return &Transcriber{deps: deps, runs: newRegistry(), requests: newRequests(deps)}
}

// Close cancels every transcription and waits for them. A transcription requested after Close is not started.
func (t *Transcriber) Close() { t.runs.close() }

// GetShownVaultID returns the vault the window of the host shows.
func (t *Transcriber) GetShownVaultID(ctx context.Context) (domain.VaultID, error) {
	return t.deps.Files.GetShownVaultID(ctx)
}

// IsRunning reports whether a run transcribes the recording of the vault.
func (t *Transcriber) IsRunning(vault domain.VaultID, path string) bool {
	return t.runs.isRunning(vault, path)
}

// Start transcribes the recording of the vault in the background, the shown vault for an empty id, as a person asked
// for it. Where the run could not end with a transcript it is not started, and the error is ErrCannotStart.
func (t *Transcriber) Start(ctx context.Context, vault domain.VaultID, path string) error {
	vault, err := t.getVaultID(ctx, vault)
	if err != nil {
		return err
	}
	spoken, err := t.check(ctx, vault, path)
	if err != nil {
		return err
	}
	isStarted, err := t.start(ctx, run{vault: vault, path: path, spoken: spoken, origin: byPerson, retry: nil})
	if err != nil {
		return err
	}
	if !isStarted {
		return fmt.Errorf("%s: %w", path, ErrAlreadyTranscribing)
	}
	return nil
}

// Create transcribes the recording as the agent asked for it, unless a run has it or its transcript is there. Unlike
// Start it takes a recording whose model is still downloading: the run waits for it.
func (t *Transcriber) Create(ctx context.Context, vault domain.VaultID, path string) (Outcome, error) {
	if vault == "" {
		return Outcome{}, errNoVault
	}
	out := Outcome{TaskID: getTaskID(vault, path), Path: path, State: StateRunning, Version: ""}
	if t.IsRunning(vault, path) {
		return out, nil
	}
	spoken, err := t.checkRecording(ctx, vault, path)
	if err != nil {
		return Outcome{}, err
	}
	version, isDone, err := findTranscript(ctx, t.deps.GetVault(vault).Texts, path)
	if err != nil {
		return Outcome{}, err
	}
	if isDone {
		out.State, out.Version = StateDone, version
		return out, nil
	}
	isStarted, err := t.start(ctx, run{vault: vault, path: path, spoken: spoken, origin: byPerson, retry: nil})
	if err != nil {
		return Outcome{}, err
	}
	if isStarted {
		out.State = StateStarted
	}
	return out, nil
}

// StartInBackground transcribes the recording as work the plugin started on its own, which waits for the model and
// behind the work people asked for. A run that ends with nothing decided calls retry before it ends.
func (t *Transcriber) StartInBackground(ctx context.Context, vault domain.VaultID, path string, retry func()) (State, error) {
	if t.IsRunning(vault, path) {
		return StateRunning, nil
	}
	spoken, err := language.Find(t.deps.GetLanguage())
	if err != nil {
		return 0, err
	}
	_, isDone, err := findTranscript(ctx, t.deps.GetVault(vault).Texts, path)
	if err != nil {
		return 0, err
	}
	if isDone {
		return StateDone, nil
	}
	isStarted, err := t.start(ctx, run{vault: vault, path: path, spoken: spoken, origin: automatic, retry: retry})
	if err != nil {
		return 0, err
	}
	if !isStarted {
		return StateRunning, nil
	}
	return StateStarted, nil
}

// Resume starts the transcriptions of the vault a person asked for that an earlier process of the plugin did not end.
func (t *Transcriber) Resume(ctx context.Context, vault domain.VaultID) error {
	kept, err := t.requests.list(ctx, vault)
	if err != nil {
		return err
	}
	for path, request := range kept {
		spoken, err := language.Find(request.Language)
		if err != nil {
			t.requests.remove(ctx, vault, path)
			continue
		}
		if _, err := t.start(ctx, run{vault: vault, path: path, spoken: spoken, origin: resumed, retry: nil}); err != nil {
			return err
		}
	}
	return nil
}

func (t *Transcriber) getVaultID(ctx context.Context, vault domain.VaultID) (domain.VaultID, error) {
	if vault != "" {
		return vault, nil
	}
	shown, err := t.GetShownVaultID(ctx)
	if err != nil {
		return "", fmt.Errorf("get the shown vault: %w", err)
	}
	return shown, nil
}

func (t *Transcriber) check(ctx context.Context, vault domain.VaultID, path string) (language.Language, error) {
	spoken, err := t.checkRecording(ctx, vault, path)
	if err != nil {
		return language.Language{}, err
	}
	if err := t.deps.Models.Check(ctx, spoken); err != nil {
		return language.Language{}, errors.Join(ErrCannotStart, err)
	}
	return spoken, nil
}

func (t *Transcriber) checkRecording(ctx context.Context, vault domain.VaultID, path string) (language.Language, error) {
	if !recording.IsRecording(path) {
		return language.Language{}, fmt.Errorf("%s: %w", path, errors.Join(ErrCannotStart, errNoRecording))
	}
	spoken, err := language.Find(t.deps.GetLanguage())
	if err != nil {
		return language.Language{}, errors.Join(ErrCannotStart, err)
	}
	raw, err := t.deps.Files.ReadFile(ctx, vault, path)
	if err != nil {
		return language.Language{}, fmt.Errorf("read %s: %w", path, err)
	}
	if _, err := t.deps.OpenRecording(raw); err != nil {
		return language.Language{}, fmt.Errorf("%s: %w", path, errors.Join(ErrCannotStart, err))
	}
	return spoken, nil
}

func (t *Transcriber) start(ctx context.Context, r run) (bool, error) {
	key, isClaimed := t.runs.claim(r.vault, r.path)
	if !isClaimed {
		if t.runs.hasClosed() {
			return false, errClosed
		}
		return false, nil
	}
	if err := t.deps.Queue.ReportTask(ctx, r.newTask(taskTranscribing)); err != nil {
		t.runs.release(key)
		t.runs.endRun()
		return false, err
	}
	if r.origin == byPerson {
		t.requests.add(ctx, r.vault, r.path, transcript.Request{Language: r.spoken.Tag})
	}
	go func() {
		defer t.runs.endRun()
		lifetime := context.WithoutCancel(ctx)
		runCtx, cancel := t.runs.cancelOnClose(lifetime)
		defer cancel()
		err := t.transcribe(runCtx, r)
		t.runs.release(key)
		t.end(lifetime, r, err)
		t.deps.NotifyRunEnd(lifetime, r.vault, r.path)
	}()
	return true, nil
}

// end settles the task and the request of a run. A run that was canceled, or whose model could not be downloaded, is
// started again later.
func (t *Transcriber) end(ctx context.Context, r run, err error) {
	isCanceled := errors.Is(err, context.Canceled)
	if err != nil && !isCanceled {
		t.deps.Report("transcribe "+r.path, err)
	}
	isDecided := !isCanceled && !errors.Is(err, errNoModel)
	if r.origin != automatic && isDecided {
		t.requests.remove(ctx, r.vault, r.path)
	}
	if r.retry != nil && !isDecided {
		r.retry()
	}
	if err == nil || isCanceled || r.origin == automatic && !isDecided {
		t.finishTask(ctx, r)
		return
	}
	failed := r.newTask(taskTranscribing)
	failed.FailureReason = err.Error()
	t.reportTask(ctx, failed)
}

func (t *Transcriber) finishTask(ctx context.Context, r run) {
	if err := t.deps.Queue.FinishTask(ctx, r.getTaskID()); err != nil {
		t.deps.Report("finish the task of "+r.path, err)
	}
}

func (r run) newTask(title string) host.Task {
	return host.Task{
		ID: r.getTaskID(), Title: title, Detail: r.path, IsUserStarted: r.origin != automatic,
		CompletedCount: 0, TotalCount: 0, Unit: host.UnitThings, FailureReason: "",
	}
}

func (t *Transcriber) reportTask(ctx context.Context, task host.Task) {
	if err := t.deps.Queue.ReportTask(ctx, task); err != nil && ctx.Err() == nil {
		t.deps.Report("show the task "+task.ID, err)
	}
}
