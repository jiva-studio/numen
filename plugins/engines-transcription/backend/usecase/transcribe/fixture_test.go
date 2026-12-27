package transcribe

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/runs"
)

const (
	lecture      = "assets/lecture.wav"
	lectureSound = "RIFF the bytes of a lecture"
	lectureTask  = "transcription:Lectures:" + lecture
	// lectureText is what the model of a scene hears in the lecture.
	lectureText = "first words\nsecond words\n"
	// workDeadline is how long a transcription may run before the test fails.
	workDeadline = time.Minute
)

var errBoom = errors.New("boom")

func getLectureKey() string { return domain.HashContent([]byte(lectureSound)) }

func newRunSet() RunSet {
	registry := runs.NewRegistry()
	return RunSet{Runs: registry, Shutdown: registry, Tasks: registry}
}

// heardModel returns, for every audio segment, the words configured for the moment the segment
// begins, and records each moment a recording was requested for segments from.
type heardModel struct {
	mu            sync.Mutex
	segments      []speech.Audio
	words         map[int]string
	openErr       error
	closeErr      error
	segmentErr    error
	transcribeErr error
	onOpen        func(ctx context.Context) error
	onTranscribe  func()
	opened        int
	segmentStarts []int
	batchCounts   []int
}

func (m *heardModel) Open(ctx context.Context, _ []byte) (ports.Recording, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if m.onOpen != nil {
		if err := m.onOpen(ctx); err != nil {
			return nil, err
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.openErr != nil {
		return nil, m.openErr
	}
	m.opened++
	return heardRecording{model: m}, nil
}

func (m *heardModel) Transcribe(ctx context.Context, audio speech.Audio) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if m.onTranscribe != nil {
		m.onTranscribe()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.words[audio.From], m.transcribeErr
}

func (m *heardModel) getOpenedCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.opened
}

type heardRecording struct {
	model *heardModel
}

func (r heardRecording) GetDuration() int {
	if len(r.model.segments) == 0 {
		return 0
	}
	return r.model.segments[len(r.model.segments)-1].To
}

func (r heardRecording) GetSegments(ctx context.Context, from, count int) ([]speech.Audio, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.model.mu.Lock()
	defer r.model.mu.Unlock()
	if r.model.segmentErr != nil {
		return nil, r.model.segmentErr
	}
	r.model.segmentStarts = append(r.model.segmentStarts, from)
	r.model.batchCounts = append(r.model.batchCounts, count)
	var out []speech.Audio
	for _, one := range r.model.segments {
		if one.From >= from && len(out) < count {
			out = append(out, one)
		}
	}
	return out, nil
}

func (r heardRecording) Close() error { return r.model.closeErr }

// setSegments gives the recording the number of segments of a second each, and returns their text.
func (m *heardModel) setSegments(count int) string {
	m.segments, m.words = nil, map[int]string{}
	var text strings.Builder
	for i := range count {
		m.segments = append(m.segments, speech.Audio{From: i * 1000, To: (i + 1) * 1000})
		m.words[i*1000] = "word"
		text.WriteString("word\n")
	}
	return text.String()
}

// scene is the transcriber and the requests over the shown vault Lectures, which holds one recording, and the empty
// vault Chemistry.
type scene struct {
	space       *testsupport.Space
	chemistry   *testsupport.Space
	spaces      testsupport.Spaces
	queue       *testsupport.Queue
	model       *heardModel
	modelErr    error
	transcriber *Transcriber
	requests    *Requests
	reportedMu  sync.Mutex
	reported    []string
}

func newScene(t *testing.T) *scene {
	t.Helper()
	s := &scene{
		space: testsupport.NewSpace("Lectures"), chemistry: testsupport.NewSpace("Chemistry"), queue: testsupport.NewQueue(),
		model: &heardModel{
			segments: []speech.Audio{{From: 0, To: 1000}, {From: 1000, To: 2500}},
			words:    map[int]string{0: "first words", 1000: "second words"},
		},
	}
	s.space.Vault.SetFile(lecture, lectureSound)
	s.spaces = testsupport.NewSpaces(s.space, s.chemistry)
	s.connect(t, s.newHost())
	return s
}

func (s *scene) newHost() Host {
	return Host{
		Files:     s.spaces,
		GetFolder: func(id domain.VaultID) Folder { return s.spaces.Get(id).Folder },
		GetTexts:  func(id domain.VaultID) host.TextVersions { return s.spaces.Get(id).Texts },
		Queue:     s.queue,
		Format:    transcriptjson.Codec{},
		Runs:      newRunSet(),
	}
}

// connect makes the transcriber and the requests of the scene anew over the host.
func (s *scene) connect(t *testing.T, h Host) {
	t.Helper()
	s.transcriber = NewTranscriber(h, func(context.Context) (ports.Recognizer, error) { return s.model, s.modelErr },
		func(what string, _ error) {
			s.reportedMu.Lock()
			defer s.reportedMu.Unlock()
			s.reported = append(s.reported, what)
		})
	t.Cleanup(s.transcriber.Close)
	s.requests = NewRequests(s.transcriber, func(id domain.VaultID) Vault { return s.spaces.Get(id).Vault }, h.GetTexts)
}

func (s *scene) getReported() []string {
	s.reportedMu.Lock()
	defer s.reportedMu.Unlock()
	return slices.Clone(s.reported)
}

// blockModel makes the opening of a recording wait until release is called. started is closed by the first opening.
func (s *scene) blockModel() (started <-chan struct{}, release func()) {
	startedCh, released := make(chan struct{}), make(chan struct{})
	start := sync.OnceFunc(func() { close(startedCh) })
	s.model.onOpen = func(ctx context.Context) error {
		start()
		select {
		case <-released:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return startedCh, sync.OnceFunc(func() { close(released) })
}

// run transcribes the recording and returns the error of the run.
func (s *scene) run(t *testing.T, vault domain.VaultID, path string) error {
	t.Helper()
	key, isClaimed := s.transcriber.runs.Claim(vault, path)
	if !isClaimed {
		t.Fatalf("%s cannot be claimed", path)
	}
	return s.transcriber.runTranscription(t.Context(), key, vault, path, modelSelection{}, func(ctx context.Context) ([]byte, error) {
		return s.transcriber.files.ReadFile(ctx, vault, path)
	})
}

func (s *scene) transcribe(t *testing.T) {
	t.Helper()
	if err := s.run(t, "Lectures", lecture); err != nil {
		t.Fatal(err)
	}
}

// wait waits until every transcription has ended.
func (s *scene) wait() { s.transcriber.shutdown.Wait() }

// checkTranscript checks that the last version put for the recording is its whole transcript with the text.
func checkTranscript(t *testing.T, space *testsupport.Space, path, want string) {
	t.Helper()
	puts := slices.DeleteFunc(space.Texts.ListPuts(), func(put host.TextPut) bool { return put.Path != path })
	if len(puts) == 0 {
		t.Fatalf("no version of %s was put", path)
	}
	last := puts[len(puts)-1]
	if last.File != getFileName(last.Key) {
		t.Errorf("the last version of %s is in %s, want the whole transcript", path, last.File)
	}
	if got := readText(t, space.Folder.GetFile(last.File)); got != want {
		t.Errorf("the transcript of %s reads %q, want %q", path, got, want)
	}
}

func readText(t *testing.T, content string) string {
	t.Helper()
	var text strings.Builder
	for lines := bufio.NewScanner(strings.NewReader(content)); lines.Scan(); {
		var segment struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(lines.Bytes(), &segment); err != nil {
			t.Fatalf("read %q: %v", lines.Text(), err)
		}
		text.WriteString(segment.Text)
	}
	return text.String()
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.After(workDeadline)
	for !condition() {
		select {
		case <-deadline:
			t.Fatalf("after %v still not: %s", workDeadline, what)
		case <-time.After(time.Millisecond):
		}
	}
}
