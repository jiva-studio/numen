// Package transcribe transcribes the recordings of a vault through the Compute server and puts each transcript to
// the host as a version of kind "transcript".
package transcribe

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/recording"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/speechlanguage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

// PluginID is the identity the manifest gives the plugin.
const PluginID = "md.numen.compute"

// textKind labels the text versions the plugin creates.
const textKind domain.TextKind = "transcript"

const (
	// taskReportTimeout bounds each report of a task and the write of an answer, so a host that stops answering does not
	// hold Close.
	taskReportTimeout = 10 * time.Second
	taskTitle         = "task.transcribe"
	// unknownContentType is the type sent for an audio file of a type the plugin does not list; the server reads the
	// format from the bytes.
	unknownContentType = "application/octet-stream"
)

var (
	// ErrAlreadyTranscribing is returned for a recording another run is transcribing.
	ErrAlreadyTranscribing = errors.New("the recording is already being transcribed")
	// errNoVault is returned for a request that names no vault.
	errNoVault = errors.New("no vault")
	// errNoRecording is returned for a file whose format the Compute server does not transcribe.
	errNoRecording = errors.New("not a recording")
)

// State is what a start did for a recording.
type State int

const (
	// StateStarted is a transcription the start began.
	// gomutants:disable-next-line ARITHMETIC_BASE,INTEGER_DECREMENT,INTEGER_INCREMENT reason="the states are compared only with each other by name; the zero state comes only with an error, which is read first"
	StateStarted State = iota + 1
	// StateRunning is a transcription that was running already.
	StateRunning
	// StateDone is a recording whose transcript, of any plugin, is the live text version, or the source of it.
	StateDone
)

// Outcome is what Create did for a recording: the id of its task, the recording, the state, and with StateDone the
// live text version.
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

// Tasks is the list of tasks of the host.
type Tasks interface {
	ReportTask(ctx context.Context, task host.Task) error
	FinishTask(ctx context.Context, id string) error
}

// TextFormat is the selector of a segment of a transcript, and the file of an answer of the server.
type TextFormat interface {
	ParseAnswer(raw []byte) ([]transcript.Cue, error)
	EncodeAnswer(cues []transcript.Cue) ([]byte, error)
	// EncodeSelector returns the selector of the span between two milliseconds of the recording.
	EncodeSelector(from, to int) (domain.Selector, error)
}

// Host is what the transcriptions work through: the files of the vaults, the transcripts of each vault and the list
// of tasks.
// NotifyRunEnd is called in the goroutine of each run after another run can claim the recording, and Close waits for it.
type Host struct {
	Files        Files
	GetVault     func(domain.VaultID) Vault
	Tasks        Tasks
	NotifyRunEnd func(ctx context.Context, vault domain.VaultID, path string)
}

// Deps are what the transcriptions need: the host, the sessions of this device for a transcription a person asked for or for one the
// plugin starts on its own, the Compute server, the language of the speech as a BCP-47 tag, and where the failures of the background
// work go.
type Deps struct {
	Host        Host
	GetSessions func(isUserStarted bool) ports.AccessSessions
	Server      ports.SpeechServer
	GetLanguage func() string
	Report      func(what string, err error)
}

// Transcriber transcribes one recording at a time and reports each request as a task of the host.
type Transcriber struct {
	deps Deps
	runs *runs
}

// New returns the transcriptions over the dependencies.
func New(deps Deps) *Transcriber {
	return &Transcriber{deps: deps, runs: newRuns()}
}

// Close cancels every transcription and waits for them. A transcription requested after Close is not started.
func (t *Transcriber) Close() {
	t.runs.close()
}

// GetShownVaultID returns the vault the window of the host shows.
func (t *Transcriber) GetShownVaultID(ctx context.Context) (domain.VaultID, error) {
	return t.deps.Host.Files.GetShownVaultID(ctx)
}

// Start transcribes the recording of the vault in the background, the shown vault for an empty id, as a person
// asked for it, and returns ErrAlreadyTranscribing where a run has it. A recording whose bytes were transcribed
// before is not sent again. A language the server does not recognize is speechlanguage.ErrUnsupported and starts nothing.
func (t *Transcriber) Start(ctx context.Context, vault domain.VaultID, path string) error {
	if vault == "" {
		shown, err := t.GetShownVaultID(ctx)
		if err != nil {
			return fmt.Errorf("get the shown vault: %w", err)
		}
		vault = shown
	}
	isStarted, err := t.start(ctx, vault, path, true, runOptions{check: nil, retry: nil})
	if err != nil {
		return err
	}
	if !isStarted {
		return fmt.Errorf("%s: %w", path, ErrAlreadyTranscribing)
	}
	return nil
}

// StartInBackground transcribes the recording as work the plugin started on its own, unless a run has it or its
// transcript is done. A failed deferred version check or a run canceled by Close calls retry before the run ends.
func (t *Transcriber) StartInBackground(ctx context.Context, vault domain.VaultID, path string, retry func()) (State, error) {
	if retry != nil {
		retry = sync.OnceFunc(retry)
	}
	out, err := t.startWithVersionCheck(ctx, vault, path, false, retry)
	return out.State, err
}

// Create transcribes the recording of the vault as a person asked for it, unless a run has it or its transcript is
// done, and returns which of the three it found. A file that is no recording of a listed format is refused.
func (t *Transcriber) Create(ctx context.Context, vault domain.VaultID, path string) (Outcome, error) {
	if vault == "" {
		return Outcome{}, errNoVault
	}
	if !recording.IsRecording(path) {
		// gomutants:disable-next-line ERRORF_WRAP reason="errNoRecording is unexported and no code unwraps it, so the error reads the same either way"
		return Outcome{}, fmt.Errorf("%s: %w", path, errNoRecording)
	}
	return t.startWithVersionCheck(ctx, vault, path, true, nil)
}

type versionCheck func(context.Context) (bool, error)

type runOptions struct {
	check versionCheck
	retry func()
}

func (t *Transcriber) startWithVersionCheck(ctx context.Context, vault domain.VaultID, path string, isUserStarted bool, retry func()) (Outcome, error) {
	out := Outcome{TaskID: getTaskID(vault, path), Path: path, State: StateRunning, Version: ""}
	if t.IsRunning(vault, path) {
		return out, nil
	}
	startTask := func(check versionCheck) (Outcome, error) {
		isStarted, err := t.start(ctx, vault, path, isUserStarted, runOptions{check: check, retry: retry})
		if err != nil {
			return Outcome{}, err
		}
		if isStarted {
			out.State = StateStarted
		}
		return out, nil
	}
	// Listing versions can read the entire recording on a cache miss.
	if !t.runs.reserveCheck() {
		check := func(ctx context.Context) (bool, error) {
			_, isDone, err := t.deps.Host.GetVault(vault).findDoneVersion(ctx, path)
			if err != nil && retry != nil {
				retry()
			}
			return isDone, err
		}
		return startTask(check)
	}
	defer t.runs.releaseCheck()
	checkCtx, cancel := t.runs.cancelOnClose(ctx)
	defer cancel()
	version, isDone, err := t.deps.Host.GetVault(vault).findDoneVersion(checkCtx, path)
	if err != nil {
		return Outcome{}, err
	}
	if isDone {
		out.State, out.Version = StateDone, version
		return out, nil
	}
	return startTask(nil)
}

// IsRunning reports whether a run transcribes the recording of the vault.
func (t *Transcriber) IsRunning(vault domain.VaultID, path string) bool {
	return t.runs.isRunning(getTaskID(vault, path))
}

func getTaskID(vault domain.VaultID, path string) string {
	return "compute-transcription:" + string(vault) + ":" + path
}

func (t *Transcriber) start(ctx context.Context, vault domain.VaultID, path string, isUserStarted bool, options runOptions) (bool, error) {
	language, err := speechlanguage.GetCode(t.deps.GetLanguage())
	if err != nil {
		return false, err
	}
	taskID := getTaskID(vault, path)
	isClaimed, err := t.runs.claim(taskID)
	if err != nil || !isClaimed {
		return false, err
	}
	task := host.Task{
		ID: taskID, Title: taskTitle, Detail: path, IsUserStarted: isUserStarted,
		CompletedCount: 0, TotalCount: 0, Unit: host.UnitThings, FailureReason: "",
	}
	reportCtx, cancelReport := context.WithTimeout(ctx, taskReportTimeout)
	defer cancelReport()
	if err := t.deps.Host.Tasks.ReportTask(reportCtx, task); err != nil {
		t.runs.cancelClaim(taskID)
		// gomutants:disable-next-line RETURN_TRUE reason="every caller returns the error before it reads whether the run was started"
		return false, err
	}
	t.runs.start(context.WithoutCancel(ctx), taskID, isUserStarted, func(runCtx context.Context) {
		err := t.run(runCtx, recordingRef{vault: vault, path: path, language: language, isUserStarted: isUserStarted}, options.check)
		if err != nil && runCtx.Err() != nil && options.retry != nil {
			options.retry()
		}
		t.endTask(runCtx, task, err)
	}, func(endCtx context.Context) { t.deps.Host.NotifyRunEnd(endCtx, vault, path) })
	return true, nil
}

func (t *Transcriber) endTask(ctx context.Context, task host.Task, err error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), taskReportTimeout)
	defer cancel()
	if err == nil || errors.Is(err, context.Canceled) {
		if finishErr := t.deps.Host.Tasks.FinishTask(ctx, task.ID); finishErr != nil {
			t.deps.Report("finish the task of "+task.Detail, finishErr)
		}
		return
	}
	task.FailureReason, task.Params = GetFailureText(task.Detail, err)
	if reportErr := t.deps.Host.Tasks.ReportTask(ctx, task); reportErr != nil {
		t.deps.Report("show the failure of "+task.Detail, reportErr)
	}
	t.deps.Report("transcribe "+task.Detail, err)
}

type recordingRef struct {
	vault         domain.VaultID
	path          string
	language      string
	isUserStarted bool
}

func (t *Transcriber) run(ctx context.Context, ref recordingRef, check versionCheck) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if check != nil {
		isDone, err := check(ctx)
		if err != nil || isDone {
			return err
		}
	}
	raw, err := t.deps.Host.Files.ReadFile(ctx, ref.vault, ref.path)
	if err != nil {
		return fmt.Errorf("read %s: %w", ref.path, err)
	}
	hash := domain.HashContent(raw)
	j := job{path: ref.path, hash: hash, size: int64(len(raw)), key: hash + "-" + ref.language, vault: t.deps.Host.GetVault(ref.vault)}
	isMade, err := j.hasTranscript(ctx)
	if err != nil {
		return err
	}
	if isMade {
		return j.deleteAnswer(ctx)
	}
	cues, err := t.getAnswer(ctx, j, ref, raw)
	if err != nil {
		return err
	}
	segments, err := getSegments(j.vault.Format, cues)
	if err != nil {
		return err
	}
	if err := j.putVersion(ctx, segments); err != nil {
		return err
	}
	return j.deleteAnswer(ctx)
}

func (t *Transcriber) getAnswer(ctx context.Context, j job, ref recordingRef, raw []byte) ([]transcript.Cue, error) {
	cues, isKept, err := j.readAnswer(ctx)
	if err != nil || isKept {
		return cues, err
	}
	contentType, isListed := recording.GetContentType(j.path)
	if !isListed {
		contentType = unknownContentType
	}
	cues, err = t.transcribeRecording(ctx, t.deps.GetSessions(ref.isUserStarted), transcript.Recording{Content: raw, ContentType: contentType, Language: ref.language})
	if err != nil {
		return nil, err
	}
	// The server counted the recording, so a plugin that is closing keeps the answer too.
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), taskReportTimeout)
	defer cancel()
	if err := j.writeAnswer(writeCtx, cues); err != nil {
		t.deps.Report("keep the answer for "+j.path, err)
	}
	return cues, nil
}

func (t *Transcriber) transcribeRecording(ctx context.Context, sessions ports.AccessSessions, rec transcript.Recording) ([]transcript.Cue, error) {
	access, err := sessions.GetAccess(ctx)
	if err != nil {
		return nil, err
	}
	cues, err := t.deps.Server.TranscribeRecording(ctx, access.Addresses.Server, access.Token, rec)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return cues, err
	}
	if err := sessions.Refresh(ctx, access.Token); err != nil {
		return nil, err
	}
	if access, err = sessions.GetAccess(ctx); err != nil {
		return nil, err
	}
	return t.deps.Server.TranscribeRecording(ctx, access.Addresses.Server, access.Token, rec)
}
