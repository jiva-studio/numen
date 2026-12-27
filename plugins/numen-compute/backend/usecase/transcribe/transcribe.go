// Package transcribe transcribes the recordings of a vault through the Compute server, writes each transcript into
// the plugin's own folder of the vault's store in the common format of text versions, and records it with the host
// as a version of kind "transcript".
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
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

// PluginID is the identity the manifest gives the plugin.
const PluginID = "md.numen.compute"

// textKind labels the text versions the plugin creates.
const textKind domain.TextKind = "transcript"

const (
	// taskReportTimeout bounds each report of a task, so a host that stops answering does not hold Close.
	taskReportTimeout = 10 * time.Second
	taskTitle         = "Transcribing a recording"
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
	// StateDone is a recording whose transcript of this plugin is the live text version, or the source of it.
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

// Folder is the plugin's folder in the store of a vault, as the transcripts use it.
type Folder interface {
	host.StoreWriter
	Read(ctx context.Context, name string) ([]byte, error)
}

// Tasks is the list of tasks of the host.
type Tasks interface {
	ReportTask(ctx context.Context, task host.Task) error
	FinishTask(ctx context.Context, id string) error
}

// TextFormat is the selector of a segment of a transcript.
type TextFormat interface {
	// EncodeSelector returns the selector of the span between two milliseconds of the recording.
	EncodeSelector(from, to int) (domain.Selector, error)
}

// Host is what the transcriptions work through: the files of the vaults, the plugin's folder in the store of each
// vault, the text versions of each vault, the list of tasks, and the format of the selectors of the transcripts.
// NotifyRunEnd is called in the goroutine of each run after another run can claim the recording, and Close waits for it.
type Host struct {
	Files        Files
	GetFolder    func(domain.VaultID) Folder
	GetTexts     func(domain.VaultID) host.TextVersions
	Tasks        Tasks
	Format       TextFormat
	NotifyRunEnd func(ctx context.Context, vault domain.VaultID, path string)
}

// Deps are what the transcriptions need: the host, the sessions of this device, the Compute server, and where the
// failures of the background work go.
type Deps struct {
	Host     Host
	Sessions ports.AccessSessions
	Server   ports.SpeechServer
	Report   func(what string, err error)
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
// before is not sent again.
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
			_, isDone, err := t.findDoneVersion(ctx, vault, path)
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
	version, isDone, err := t.findDoneVersion(checkCtx, vault, path)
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
		err := t.run(runCtx, vault, path, options.check)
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
	task.FailureReason = err.Error()
	if reportErr := t.deps.Host.Tasks.ReportTask(ctx, task); reportErr != nil {
		t.deps.Report("show the failure of "+task.Detail, reportErr)
	}
	t.deps.Report("transcribe "+task.Detail, err)
}

func (t *Transcriber) run(ctx context.Context, vault domain.VaultID, path string, check versionCheck) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if check != nil {
		isDone, err := check(ctx)
		if err != nil || isDone {
			return err
		}
	}
	raw, err := t.deps.Host.Files.ReadFile(ctx, vault, path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	j := job{
		path: path, key: domain.HashContent(raw),
		folder: t.deps.Host.GetFolder(vault), texts: t.deps.Host.GetTexts(vault),
	}
	isKept, err := j.putKeptVersion(ctx)
	if err != nil || isKept {
		return err
	}
	contentType, isListed := recording.GetContentType(path)
	if !isListed {
		contentType = unknownContentType
	}
	cues, err := t.transcribeRecording(ctx, transcript.Recording{Content: raw, ContentType: contentType})
	if err != nil {
		return err
	}
	segments, err := getSegments(t.deps.Host.Format, cues)
	if err != nil {
		return err
	}
	if err := host.WriteText(ctx, j.folder, j.getFileName(), segments); err != nil {
		return err
	}
	return j.putVersion(ctx)
}

func (t *Transcriber) transcribeRecording(ctx context.Context, rec transcript.Recording) ([]transcript.Cue, error) {
	access, err := t.deps.Sessions.GetAccess(ctx)
	if err != nil {
		return nil, err
	}
	cues, err := t.deps.Server.TranscribeRecording(ctx, access.Addresses.Server, access.Token, rec)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return cues, err
	}
	if err := t.deps.Sessions.Refresh(ctx, access.Token); err != nil {
		return nil, err
	}
	if access, err = t.deps.Sessions.GetAccess(ctx); err != nil {
		return nil, err
	}
	return t.deps.Server.TranscribeRecording(ctx, access.Addresses.Server, access.Token, rec)
}

func (t *Transcriber) findDoneVersion(ctx context.Context, vault domain.VaultID, path string) (domain.TextVersionID, bool, error) {
	listing, err := t.deps.Host.GetTexts(vault).ListVersions(ctx, path)
	if err != nil {
		// gomutants:disable-next-line RETURN_TRUE reason="both callers return the error before they read whether the transcript is done"
		return "", false, err
	}
	byID := make(map[domain.TextVersionID]domain.TextVersion, len(listing.Versions))
	for _, version := range listing.Versions {
		byID[version.GetID()] = version
	}
	for id := listing.Live; ; {
		version, isFound := byID[id]
		if !isFound {
			return "", false, nil
		}
		if version.PluginID == PluginID && version.File == version.Key+fileExtension {
			return listing.Live, true, nil
		}
		// gomutants:disable-next-line STATEMENT_REMOVE reason="the live version heads a chain the host checked for cycles, so the walk never meets an id twice"
		delete(byID, id)
		id = version.Source
	}
}
