package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/hostclient"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribe"
)

const (
	lecture      = "assets/lecture.wav"
	lectureSound = "RIFF the bytes of a lecture"
	// workDeadline is how long a transcription may run before the test fails.
	workDeadline = time.Minute
)

// listeningRecognizer returns one stretch of a recording that reads "first words", but opening a
// recording waits until release is closed. The first recording it opens closes startCh.
type listeningRecognizer struct {
	startCh   chan struct{}
	startOnce sync.Once
	release   chan struct{}
	opened    atomic.Int32
}

func (r *listeningRecognizer) Open(ctx context.Context, _ []byte) (ports.Recording, error) {
	r.opened.Add(1)
	r.startOnce.Do(func() { close(r.startCh) })
	select {
	case <-r.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return oneStretch{}, nil
}

func (*listeningRecognizer) Transcribe(ctx context.Context, _ speech.Audio) (string, error) {
	return "first words", ctx.Err()
}

type oneStretch struct{}

func (oneStretch) GetDuration() int { return 1000 }

func (oneStretch) GetSegments(ctx context.Context, from, _ int) ([]speech.Audio, error) {
	if from >= 1000 {
		return nil, ctx.Err()
	}
	return []speech.Audio{{Samples: nil, From: 0, To: 1000}}, ctx.Err()
}

func (oneStretch) Close() error { return nil }

func newStubHost(space *testsupport.Space, queue host.Queue) hostclient.Host {
	return hostclient.Host{
		GetVault: func(domain.VaultID) hostclient.VaultReader { return space.NewReader() },
		Store:    func(domain.VaultID) transcribe.Folder { return space.Folder },
		GetTexts: func(domain.VaultID) host.TextVersions { return space.Texts },
		Queue:    queue,
	}
}

// wire is the commands and the tool of the plugin over the real transcriber, the vault Lectures and a
// recognizer that waits for the test.
type wire struct {
	space       *testsupport.Space
	queue       *testsupport.Queue
	recognizer  *listeningRecognizer
	transcriber *transcribe.Transcriber
	requests    *transcribe.Requests
	registry    *tools.Registry
	commands    *command.Registry
}

func newWire(t *testing.T) *wire {
	t.Helper()
	w := &wire{
		space: testsupport.NewSpace("Lectures"), queue: testsupport.NewQueue(),
		recognizer: &listeningRecognizer{startCh: make(chan struct{}), startOnce: sync.Once{}, release: make(chan struct{}), opened: atomic.Int32{}},
	}
	w.space.Vault.SetFile(lecture, lectureSound)
	hosted := newStubHost(w.space, w.queue)
	w.transcriber = transcribe.NewTranscriber(transcribe.Host{
		Files: hostclient.NewFiles(hosted.GetVault), GetFolder: hosted.Store, GetTexts: hosted.GetTexts, Queue: hosted.Queue,
		Format: transcriptjson.Codec{}, Runs: newRunSet(),
	},
		func(context.Context) (ports.Recognizer, error) { return w.recognizer, nil },
		func(string, error) {},
	)
	t.Cleanup(w.transcriber.Close)
	w.requests = transcribe.NewRequests(w.transcriber, func(id domain.VaultID) transcribe.Vault { return hosted.GetVault(id) }, hosted.GetTexts)
	registry, err := newTools(w.requests).buildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	commands, err := newCommands(w.transcriber, nil)
	if err != nil {
		t.Fatal(err)
	}
	w.registry, w.commands = registry, commands
	return w
}

func (w *wire) waitUntilStarted(t *testing.T) {
	t.Helper()
	select {
	case <-w.recognizer.startCh:
	case <-time.After(workDeadline):
		t.Fatalf("no recording was opened within %v; tasks %+v", workDeadline, w.queue.ListTasks())
	}
}

func (w *wire) waitUntilNoTask(t *testing.T) {
	t.Helper()
	deadline := time.After(workDeadline)
	for len(w.queue.ListTasks()) != 0 {
		select {
		case <-deadline:
			t.Fatalf("the tasks %+v did not end within %v", w.queue.ListTasks(), workDeadline)
		case <-time.After(time.Millisecond):
		}
	}
}
