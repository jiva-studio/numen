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

// runMark is the mark of one run that the plugin started on its own. A finished run clears the mark only
// while it is still its own, because a later run of the same recording may have set a new one.
type runMark struct{ isSet bool }

// Transcriber transcribes the recordings requested by the user, one at a time through the core's queue,
// and reports each as a task and as a timed text version that grows as the transcript is written.
type Transcriber struct {
	files     Files
	getFolder func(domain.VaultID) Folder
	getTexts  func(domain.VaultID) host.TextVersions
	queue     host.Queue
	engines   Engines
	report    func(what string, err error)

	closing   chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup

	mu         sync.Mutex
	isClosed   bool
	running    map[string]bool
	contents   map[string]chan struct{}
	background map[string]*runMark
}

// NewTranscriber is the transcriber over what the host gives the plugin. report receives the
// failures of the background work.
func NewTranscriber(
	files Files, stores func(domain.VaultID) Folder, texts func(domain.VaultID) host.TextVersions, queue host.Queue, engines Engines,
	report func(what string, err error),
) *Transcriber {
	return &Transcriber{
		files: files, getFolder: stores, getTexts: texts, queue: queue, engines: engines, report: report,
		closing: make(chan struct{}), closeOnce: sync.Once{}, wg: sync.WaitGroup{},
		mu: sync.Mutex{}, isClosed: false, running: map[string]bool{}, contents: map[string]chan struct{}{}, background: map[string]*runMark{},
	}
}

func (t *Transcriber) reportError(what string, err error) {
	t.report(what, err)
}

// Close stops every transcription and waits for them. A transcription requested after Close is not
// started.
func (t *Transcriber) Close() {
	t.mu.Lock()
	t.isClosed = true
	t.mu.Unlock()
	// gomutants:disable-next-line STATEMENT_REMOVE reason="closing channel cancels in-flight transcriptions"
	t.closeOnce.Do(func() { close(t.closing) })
	// gomutants:disable-next-line STATEMENT_REMOVE reason="Wait synchronizes shutdown with active goroutines"
	t.wg.Wait()
}

func (t *Transcriber) withClosing(ctx context.Context) (context.Context, context.CancelFunc) {
	runCtx, cancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-t.closing:
			// gomutants:disable-next-line STATEMENT_REMOVE reason="cancels runCtx when Close is called"
			cancel()
		case <-runCtx.Done():
		}
	}()
	return runCtx, cancel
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
	return t.start(ctx, vault, path, true)
}

// StartInBackground starts the transcription as Start does, as work the plugin started on its own,
// which waits behind the work people asked for.
func (t *Transcriber) StartInBackground(ctx context.Context, vault domain.VaultID, path string) (bool, error) {
	return t.start(ctx, vault, path, false)
}

func (t *Transcriber) start(ctx context.Context, vault domain.VaultID, path string, isUserStarted bool) (bool, error) {
	claimed, err := t.getClaimVault(ctx, vault)
	if err != nil {
		return false, err
	}
	key, isClaimed := t.claim(claimed, path)
	if !isClaimed {
		if t.isClosing() {
			return false, errClosed
		}
		return false, nil
	}
	taskID := getTaskID(claimed, path)
	mark := t.markBackground(taskID, !isUserStarted)
	if err := t.reportStart(ctx, claimed, path); err != nil {
		t.clearBackground(taskID, mark)
		t.clearRunning(key)
		return false, err
	}
	go func() {
		defer t.clearBackground(taskID, mark)
		// Run reports a failure as the task's error.
		// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="best-effort stderr diagnostic log does not affect transcription control flow"
		if err := t.runTranscription(context.WithoutCancel(ctx), key, claimed, path, func(ctx context.Context) ([]byte, error) {
			return t.files.ReadFile(ctx, claimed, path)
		}); err != nil && !errors.Is(err, context.Canceled) {
			t.reportError("transcribe "+path, err)
		}
	}()
	return true, nil
}

func (t *Transcriber) runTranscription(ctx context.Context, key string, vault domain.VaultID, path string, read readRecording) error {
	defer t.wg.Done()
	release := sync.OnceFunc(func() { t.releaseClaim(key) })
	defer release()
	ctx, cancel := t.withClosing(ctx)
	defer cancel()

	if err := t.reportStart(ctx, vault, path); err != nil {
		return err
	}
	return t.transcribe(ctx, vault, path, read, release)
}

func (t *Transcriber) reportStart(ctx context.Context, vault domain.VaultID, path string) error {
	return t.queue.ReportTask(ctx, host.Task{
		ID: getTaskID(vault, path), Title: taskTranscribing, Detail: path, IsUserStarted: !t.isBackground(getTaskID(vault, path)),
		// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="indeterminate task progress uses zero counts"
		CompletedCount: 0, TotalCount: 0, Unit: host.UnitThings, FailureReason: "",
	})
}

func (t *Transcriber) claim(vault domain.VaultID, path string) (string, bool) {
	key := getRunKey(vault, path)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.isClosed || t.running[key] {
		return "", false
	}
	t.running[key] = true
	t.wg.Add(1)
	return key, true
}

func getRunKey(vault domain.VaultID, path string) string { return string(vault) + "\x00" + path }

func (t *Transcriber) lockContent(ctx context.Context, vault domain.VaultID, key string, notifyWaiting func()) (func(), error) {
	id := string(vault) + "\x00" + key
	for {
		t.mu.Lock()
		held, isHeld := t.contents[id]
		if !isHeld {
			done := make(chan struct{})
			t.contents[id] = done
			t.mu.Unlock()
			return func() {
				t.mu.Lock()
				delete(t.contents, id)
				t.mu.Unlock()
				close(done)
			}, nil
		}
		t.mu.Unlock()
		notifyWaiting()
		select {
		case <-held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (t *Transcriber) isRunning(vault domain.VaultID, path string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.running[getRunKey(vault, path)]
}

func (t *Transcriber) findLiveVersionOfWholeTranscript(ctx context.Context, vault domain.VaultID, path string) (domain.TextVersion, bool, error) {
	listing, err := t.getTexts(vault).ListVersions(ctx, path)
	if err != nil {
		return domain.TextVersion{}, false, err
	}
	byID := make(map[domain.TextVersionID]domain.TextVersion, len(listing.Versions))
	for _, version := range listing.Versions {
		byID[version.GetID()] = version
	}
	live := byID[listing.Live]
	for id := listing.Live; ; {
		version, isFound := byID[id]
		if !isFound {
			return domain.TextVersion{}, false, nil
		}
		if version.PluginID == PluginID && isWholeFile(version) {
			return live, true, nil
		}
		delete(byID, id)
		id = version.Source
	}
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
	t.releaseClaim(key)
	t.wg.Done()
}

func (t *Transcriber) markBackground(taskID string, isBackground bool) *runMark {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !isBackground {
		delete(t.background, taskID)
		return nil
	}
	mark := &runMark{isSet: true}
	t.background[taskID] = mark
	return mark
}

func (t *Transcriber) clearBackground(taskID string, mark *runMark) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if mark != nil && t.background[taskID] == mark {
		delete(t.background, taskID)
	}
}

func (t *Transcriber) isBackground(taskID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.background[taskID] != nil
}

func (t *Transcriber) releaseClaim(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.running, key)
}

func (t *Transcriber) isClosing() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.isClosed
}
