// Package transcribe starts the transcriptions of the recordings: those a person or the agent asks for, those the
// plugin begins on its own, and those an earlier process of the plugin did not end.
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
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

var (
	// ErrCannotStart is a recording this plugin cannot transcribe now: its format, its language, or a missing model.
	ErrCannotStart = errors.New("the recording cannot be transcribed on this device now")
	// ErrAlreadyTranscribing is a recording another run is transcribing.
	ErrAlreadyTranscribing = errors.New("the recording is already being transcribed")

	errPanicked    = errors.New("the transcription stopped on an internal error")
	errNoVault     = errors.New("the call names no vault")
	errNoRecording = errors.New("the file is not a " + recording.JoinFormatNames() + " recording")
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

// Files reads the files of the vaults known to the host.
type Files interface {
	ReadFile(ctx context.Context, vault domain.VaultID, path string) ([]byte, error)
	// GetShownVaultID returns the vault the window of the host shows.
	GetShownVaultID(ctx context.Context) (domain.VaultID, error)
}

// Runs counts the runs under way, one for each recording.
type Runs interface {
	// Claim returns false where a run holds the recording, and an error once the runs are closed. A claimed run ends with
	// End.
	Claim(vault domain.VaultID, path string) (bool, error)
	Release(vault domain.VaultID, path string)
	End()
	IsRunning(vault domain.VaultID, path string) bool
	// CancelOnClose derives from ctx a context that the end of the plugin also cancels.
	CancelOnClose(ctx context.Context) (context.Context, context.CancelFunc)
}

// Requests keeps the transcriptions people asked for until they end.
type Requests interface {
	// List returns the languages the transcriptions of the vault were asked in, by the path of the recording.
	List(ctx context.Context, vault domain.VaultID) (map[string]transcript.Request, error)
	Add(ctx context.Context, vault domain.VaultID, path string, request transcript.Request)
	Remove(ctx context.Context, vault domain.VaultID, path string)
}

// Tasks shows the transcriptions to the person.
type Tasks interface {
	Start(ctx context.Context, job ports.Job) error
	Fail(ctx context.Context, job ports.Job, reason error)
	Finish(ctx context.Context, job ports.Job)
}

// Deps are what the starts need. CheckSound returns an error for a file whose sound cannot be read. NotifyRunEnd is
// called in the goroutine of each run after another run can claim the recording.
type Deps struct {
	Files        Files
	GetTexts     func(domain.VaultID) host.TextVersions
	Tasks        Tasks
	Runs         Runs
	Requests     Requests
	CheckModel   func(ctx context.Context, spoken language.Language) error
	CheckPending func(ctx context.Context, spoken language.Language, vault domain.VaultID) bool
	CheckSound   func(raw []byte) error
	GetLanguage  func() string
	Transcribe   func(ctx context.Context, job ports.Job) error
	NotifyRunEnd func(ctx context.Context, vault domain.VaultID, path string)
	Report       func(what string, err error)
}

// Transcriber starts the transcriptions and settles them when they end.
type Transcriber struct {
	deps Deps
}

// New returns the starts over the dependencies.
func New(deps Deps) *Transcriber { return &Transcriber{deps: deps} }

// IsRunning reports whether a run transcribes the recording of the vault.
func (t *Transcriber) IsRunning(vault domain.VaultID, path string) bool {
	return t.deps.Runs.IsRunning(vault, path)
}

// Start transcribes the recording of the vault in the background, the shown vault for an empty id, as a person asked
// for it. Where the run could not end with a transcript it is not started, and the error is ErrCannotStart.
func (t *Transcriber) Start(ctx context.Context, vault domain.VaultID, path string) error {
	if vault == "" {
		shown, err := t.deps.Files.GetShownVaultID(ctx)
		if err != nil {
			return fmt.Errorf("get the shown vault: %w", err)
		}
		vault = shown
	}
	if t.IsRunning(vault, path) {
		return fmt.Errorf("%s: %w", path, ErrAlreadyTranscribing)
	}
	spoken, err := t.checkRecording(ctx, vault, path)
	if err != nil {
		return err
	}
	if err := t.deps.CheckModel(ctx, spoken); err != nil {
		return errors.Join(ErrCannotStart, err)
	}
	state, err := t.start(ctx, ports.Job{Vault: vault, Path: path, Spoken: spoken, Origin: ports.ByPerson}, nil)
	if err != nil {
		return err
	}
	if state == StateRunning {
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
	job := ports.Job{Vault: vault, Path: path, Spoken: language.Language{Tag: "", Model: "", Code: ""}, Origin: ports.ByPerson}
	out := Outcome{TaskID: job.GetTaskID(), Path: path, State: StateRunning, Version: ""}
	if t.IsRunning(vault, path) {
		return out, nil
	}
	spoken, err := t.checkRecording(ctx, vault, path)
	if err != nil {
		return Outcome{}, err
	}
	listing, err := t.deps.GetTexts(vault).ListVersions(ctx, path)
	if err != nil {
		return Outcome{}, err
	}
	if transcript.HasWhole(listing.Versions) {
		out.State, out.Version = StateDone, listing.Live
		return out, nil
	}
	job.Spoken = spoken
	out.State, err = t.start(ctx, job, nil)
	return out, err
}

// StartInBackground transcribes the recording as work the plugin started on its own, which waits for the model and
// behind the work people asked for. A run that ends with nothing decided calls retry before it ends.
func (t *Transcriber) StartInBackground(ctx context.Context, vault domain.VaultID, path string, spoken language.Language, retry func()) (State, error) {
	if t.IsRunning(vault, path) {
		return StateRunning, nil
	}
	listing, err := t.deps.GetTexts(vault).ListVersions(ctx, path)
	if err != nil {
		return 0, err
	}
	if transcript.HasWhole(listing.Versions) {
		return StateDone, nil
	}
	return t.start(ctx, ports.Job{Vault: vault, Path: path, Spoken: spoken, Origin: ports.Automatic}, retry)
}

// Resume starts the transcriptions of the vault a person asked for that an earlier process of the plugin did not end.
func (t *Transcriber) Resume(ctx context.Context, vault domain.VaultID) error {
	kept, err := t.deps.Requests.List(ctx, vault)
	if err != nil {
		return err
	}
	ready := map[string]bool{}
	for path, request := range kept {
		if t.IsRunning(vault, path) {
			continue
		}
		spoken, err := language.Find(request.Language)
		if err != nil {
			t.deps.Requests.Remove(ctx, vault, path)
			continue
		}
		if _, checked := ready[spoken.Model]; !checked {
			ready[spoken.Model] = t.deps.CheckPending(ctx, spoken, vault)
		}
		if !ready[spoken.Model] {
			continue
		}
		if _, err := t.start(ctx, ports.Job{Vault: vault, Path: path, Spoken: spoken, Origin: ports.Resumed}, nil); err != nil {
			return err
		}
	}
	return ctx.Err()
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
	if err := catchPanic(func() error { return t.deps.CheckSound(raw) }); err != nil {
		return language.Language{}, fmt.Errorf("%s: %w", path, errors.Join(ErrCannotStart, err))
	}
	return spoken, nil
}

func (t *Transcriber) start(ctx context.Context, job ports.Job, retry func()) (State, error) {
	runs := t.deps.Runs
	isClaimed, err := runs.Claim(job.Vault, job.Path)
	if err != nil {
		return 0, err
	}
	if !isClaimed {
		return StateRunning, nil
	}
	isWanted, err := t.isStillWanted(ctx, job)
	if err == nil && isWanted {
		err = t.deps.Tasks.Start(ctx, job)
	}
	if err != nil || !isWanted {
		runs.Release(job.Vault, job.Path)
		runs.End()
		return StateDone, err
	}
	if job.Origin == ports.ByPerson {
		t.deps.Requests.Add(ctx, job.Vault, job.Path, transcript.Request{Language: job.Spoken.Tag})
	}
	go func() {
		defer runs.End()
		lifetime := context.WithoutCancel(ctx)
		runCtx, cancel := runs.CancelOnClose(lifetime)
		defer cancel()
		err := catchPanic(func() error { return t.deps.Transcribe(runCtx, job) })
		// A later run of the recording has the same request and the same task, so this one settles them first.
		t.settle(lifetime, job, retry, err)
		runs.Release(job.Vault, job.Path)
		t.deps.NotifyRunEnd(lifetime, job.Vault, job.Path)
	}()
	return StateStarted, nil
}

func (t *Transcriber) isStillWanted(ctx context.Context, job ports.Job) (bool, error) {
	if job.Origin != ports.Resumed {
		return true, nil
	}
	kept, err := t.deps.Requests.List(ctx, job.Vault)
	_, isKept := kept[job.Path]
	return isKept, err
}

func catchPanic(run func() error) (err error) {
	// A damaged recording can make a decoder panic. On the phone the plugin runs in the application, which would end at
	// each start that resumes the recording.
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("%w: %v", errPanicked, cause)
		}
	}()
	return run()
}

func isWithoutModel(err error) bool {
	return errors.Is(err, ports.ErrNoModel) || errors.Is(err, ports.ErrModelMissing)
}

func (t *Transcriber) settle(ctx context.Context, job ports.Job, retry func(), err error) {
	isCanceled := errors.Is(err, context.Canceled)
	if err != nil && !isCanceled {
		t.deps.Report("transcribe "+job.Path, err)
	}
	// A run that is not decided starts again later.
	isDecided := !isCanceled && !isWithoutModel(err)
	isAutomatic := job.Origin == ports.Automatic
	if !isAutomatic && isDecided {
		t.deps.Requests.Remove(ctx, job.Vault, job.Path)
	}
	if retry != nil && !isDecided {
		retry()
	}
	if err == nil || isCanceled || isAutomatic && !isDecided {
		t.deps.Tasks.Finish(ctx, job)
		return
	}
	t.deps.Tasks.Fail(ctx, job, err)
}
