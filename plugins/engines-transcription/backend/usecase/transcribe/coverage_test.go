package transcribe

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
)

type activeVaultFiles struct {
	vault *hosttest.Vault
}

func (f activeVaultFiles) ReadFile(ctx context.Context, vault domain.VaultID, path string) ([]byte, error) {
	raw, _, err := f.vault.With(vault).Read(ctx, path)
	return raw, err
}

func (f activeVaultFiles) GetActiveVaultID(ctx context.Context) (domain.VaultID, error) {
	v, err := f.vault.GetVault(ctx)
	return v.ID, err
}

func TestRequestsIsRunningShownVaultAndBackground(t *testing.T) {
	vault := hosttest.New("Lectures")
	vault.WriteFile("lectures/a.wav", "RIFF bytes")

	block := &blockingModel{
		heardModel: &heardModel{
			segments: []speech.Audio{{From: 0, To: 1000}},
			words:    map[int]string{0: "hello"},
		},
		startCh: make(chan struct{}),
		release: make(chan struct{}),
	}
	files := activeVaultFiles{vault: vault}
	texts := hosttest.NewTexts(vault.Vault().ID, PluginID)
	tr := NewTranscriber(Host{Runs: newRunSet(),
		Files:     files,
		GetFolder: func(id domain.VaultID) Folder { return vault.With(id).Store() },
		GetTexts:  func(id domain.VaultID) host.TextVersions { return texts.With(id) },
		Queue:     hosttest.NewQueue(),
		Format:    transcriptjson.Codec{},
	},
		func(context.Context) (ports.Recognizer, error) { return block, nil },
		func(string, error) {},
	)
	defer tr.Close()

	reqs := NewRequests(tr, func(id domain.VaultID) Vault { return vault.With(id) }, func(id domain.VaultID) host.TextVersions { return texts.With(id) })

	shown, err := reqs.GetShownVaultID(t.Context())
	if err != nil || shown != vault.Vault().ID {
		t.Fatalf("GetShownVaultID = %q, %v; want %q", shown, err, vault.Vault().ID)
	}
	if reqs.IsRunning(shown, "lectures/a.wav") {
		t.Fatal("IsRunning before start = true, want false")
	}

	out, err := reqs.CreateInBackground(t.Context(), shown, "lectures/a.wav")
	if err != nil {
		t.Fatalf("CreateInBackground: %v", err)
	}
	if out.State != StateStarted {
		t.Errorf("State = %q, want %q", out.State, StateStarted)
	}
	<-block.startCh
	if !reqs.IsRunning(shown, "lectures/a.wav") {
		t.Error("IsRunning while blocked = false, want true")
	}
	close(block.release)
	tr.Close()

	// Create returns error from start when transcriber is already shutdown.
	if _, err := reqs.Create(t.Context(), shown, "lectures/a.wav"); err == nil {
		t.Error("Create after Close succeeded, want error")
	}
}

type failingQueue struct {
	*hosttest.Queue
	reportErr  error
	finishErr  error
	releaseErr error
	waitingCh  chan struct{}
}

type failingTurn struct {
	releaseErr error
	waitingCh  chan struct{}
}

func (f failingTurn) WatchWaiting() <-chan struct{} { return f.waitingCh }
func (f failingTurn) Release() error                { return f.releaseErr }

func (q failingQueue) ReportTask(context.Context, host.Task) error { return q.reportErr }
func (q failingQueue) FinishTask(context.Context, string) error    { return q.finishErr }
func (q failingQueue) EnqueueWork(context.Context, host.Work) (host.Turn, error) {
	return failingTurn{releaseErr: q.releaseErr, waitingCh: q.waitingCh}, nil
}

func TestReportFinishAndYieldTurnErrors(t *testing.T) {
	vault := hosttest.New("Lectures")
	var mu sync.Mutex
	var reported []string
	waiting := make(chan struct{})
	close(waiting)

	errReport := errors.New("report failed")
	errFinish := errors.New("finish failed")
	errRelease := errors.New("release failed")

	q := failingQueue{
		Queue:      hosttest.NewQueue(),
		reportErr:  errReport,
		finishErr:  errFinish,
		releaseErr: errRelease,
		waitingCh:  waiting,
	}
	texts := hosttest.NewTexts(vault.Vault().ID, PluginID)
	tr := NewTranscriber(Host{Runs: newRunSet(),
		Files:     activeVaultFiles{vault: vault},
		GetFolder: func(id domain.VaultID) Folder { return vault.With(id).Store() },
		GetTexts:  func(id domain.VaultID) host.TextVersions { return texts.With(id) },
		Queue:     q,
		Format:    transcriptjson.Codec{},
	},
		func(context.Context) (ports.Recognizer, error) { return nil, errors.New("unused") },
		func(what string, _ error) {
			mu.Lock()
			reported = append(reported, what)
			mu.Unlock()
		},
	)
	defer tr.Close()

	tr.transcription.reportTask(t.Context(), host.Task{ID: "t1"})
	tr.transcription.finishTask(t.Context(), "v1", "a.wav")

	j := &job{turn: failingTurn{releaseErr: errRelease, waitingCh: waiting}}
	if err := tr.transcription.yieldTurn(t.Context(), j); !errors.Is(err, errRelease) {
		t.Errorf("yieldTurn err = %v, want %v", err, errRelease)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(reported) != 2 {
		t.Errorf("reported = %v, want 2 entries", reported)
	}
}

type readFailFolder struct {
	Folder
	readErr error
}

func (f readFailFolder) Read(context.Context, string) ([]byte, error) {
	return nil, f.readErr
}

func TestAppendBatchReadError(t *testing.T) {
	vault := hosttest.New("Lectures")
	errRead := errors.New("read partial failed")
	store := transcripts{store: readFailFolder{Folder: vault.Store(), readErr: errRead}, format: transcriptjson.Codec{}}
	err := store.appendBatch(t.Context(), "k1", []transcript.Cue{{Text: "hi", From: 0, To: 500}}, 500)
	if !errors.Is(err, errRead) {
		t.Errorf("appendBatch err = %v, want %v", err, errRead)
	}
}
