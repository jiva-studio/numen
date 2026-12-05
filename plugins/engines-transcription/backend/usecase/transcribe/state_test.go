package transcribe

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
)

var errModelCrashed = errors.New("the model crashed")

func getLectureKey() string { return domain.HashContent([]byte(lectureSound)) }

func (s *scene) listFolder(t *testing.T) []string {
	t.Helper()
	listed, err := s.store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(listed))
	for _, file := range listed {
		names = append(names, file.Name)
	}
	slices.Sort(names)
	return names
}

func (s *scene) failAfterFirstSecond(t *testing.T) {
	t.Helper()
	cues := []transcript.Cue{{Text: "heard before", From: 0, To: 1000}}
	if err := (transcripts{store: s.store, format: transcriptjson.Codec{}}).appendBatch(t.Context(), getLectureKey(), cues, 1000); err != nil {
		t.Fatal(err)
	}
	s.model.transcribeErr = errModelCrashed
	if err := transcribeNow(t.Context(), s.transcriber, s.vault.Vault().ID, lecture); !errors.Is(err, errModelCrashed) {
		t.Fatalf("the failing run returned %v, want the model's error", err)
	}
	s.model.transcribeErr = nil
}

func TestFailureAfterPartialProgressKeepsProgressAndReasonInOneFile(t *testing.T) {
	s := newScene(t)
	s.failAfterFirstSecond(t)

	key := getLectureKey()
	if names := s.listFolder(t); !slices.Equal(names, []string{key + ".partial.jsonl", key + ".state.json"}) {
		t.Fatalf("the folder holds %v, want the partial transcript and its state", names)
	}
	raw, err := s.store.Read(t.Context(), key+".state.json")
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		MS      int    `json:"ms"`
		Failure string `json:"failure"`
	}
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	if state.MS != 1000 || !strings.Contains(state.Failure, errModelCrashed.Error()) {
		t.Errorf("the state reads %s, want 1000 ms and the model's error", raw)
	}
}

func TestStartAfterFailureResumesFromTheProgress(t *testing.T) {
	s := newScene(t)
	s.failAfterFirstSecond(t)

	if _, err := s.transcriber.Start(t.Context(), s.vault.Vault().ID, lecture); err != nil {
		t.Fatal(err)
	}
	s.transcriber.runs.Shutdown.Wait()

	if starts := s.model.getSegmentStarts(); slices.Contains(starts, 0) {
		t.Errorf("the recording was asked for segments from %v, want every run to resume from 1000", starts)
	}
	if _, text := s.readLiveVersionAndText(t); text != "heard before\nsecond words\n" {
		t.Errorf("the version reads %q", text)
	}
	if names := s.listFolder(t); !slices.Equal(names, []string{getLectureKey() + ".jsonl"}) {
		t.Errorf("the folder holds %v, want the transcript alone", names)
	}
}

func TestBackgroundStartSkipsFailedPartialTranscript(t *testing.T) {
	s := newScene(t)
	s.failAfterFirstSecond(t)

	if _, err := s.transcriber.StartInBackground(t.Context(), s.vault.Vault().ID, lecture); err != nil {
		t.Fatal(err)
	}
	s.transcriber.runs.Shutdown.Wait()

	if s.model.opened != 1 {
		t.Errorf("the recording was opened %d times, want only by the failed run", s.model.opened)
	}
	key := getLectureKey()
	if names := s.listFolder(t); !slices.Equal(names, []string{key + ".partial.jsonl", key + ".state.json"}) {
		t.Errorf("the folder holds %v, want the partial transcript and its state", names)
	}
}

func TestUnreadableStateDropsThePartialTranscript(t *testing.T) {
	s := newScene(t)
	key := getLectureKey()
	s.store.WriteFile(key+".partial.jsonl", []byte(`{"text":"heard before\n","selector":{"t":[0,1]}}`+"\n"))
	s.store.WriteFile(key+".state.json", []byte("{broken"))

	s.transcribe(t)

	if starts := s.model.getSegmentStarts(); len(starts) == 0 || starts[0] != 0 {
		t.Errorf("the recording was asked for segments from %v, want from 0 first", starts)
	}
	if _, text := s.readLiveVersionAndText(t); text != "first words\nsecond words\n" {
		t.Errorf("the version reads %q", text)
	}
	if names := s.listFolder(t); !slices.Equal(names, []string{key + ".jsonl"}) {
		t.Errorf("the folder holds %v, want the transcript alone", names)
	}
}

func TestProgressWithoutItsPartialTranscriptKeepsTheFailure(t *testing.T) {
	s := newScene(t)
	key := getLectureKey()
	s.store.WriteFile(key+".state.json", []byte(`{"ms":500,"size":10,"failure":"the model crashed"}`))
	store := transcripts{store: s.store, format: transcriptjson.Codec{}}

	if ms, err := store.readProgress(t.Context(), key); ms != 0 || err != nil {
		t.Fatalf("readProgress = (%d, %v), want (0, nil)", ms, err)
	}
	raw, err := s.store.Read(t.Context(), key+".state.json")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"failure":"the model crashed"}` {
		t.Errorf("the state reads %s, want the failure alone", raw)
	}
	if err := store.clearFailure(t.Context(), key); err != nil {
		t.Fatal(err)
	}
	if names := s.listFolder(t); len(names) != 0 {
		t.Errorf("the folder holds %v, want nothing once the state is empty", names)
	}
}

func TestUnreadableStateFolderFailsTheStateOperations(t *testing.T) {
	s := newScene(t)
	errDisk := errors.New("disk error")
	store := transcripts{store: &faultyStore{Folder: s.store, readErr: func(name string) error {
		if strings.HasSuffix(name, ".state.json") {
			return errDisk
		}
		return nil
	}}, format: transcriptjson.Codec{}}
	ctx := t.Context()

	if isFailed, err := store.hasFailed(ctx, "k"); isFailed || !errors.Is(err, errDisk) {
		t.Errorf("hasFailed = (%v, %v), want (false, errDisk)", isFailed, err)
	}
	if err := store.writeFailure(ctx, "k", errModelCrashed); !errors.Is(err, errDisk) {
		t.Errorf("writeFailure = %v, want errDisk", err)
	}
	if err := store.clearFailure(ctx, "k"); !errors.Is(err, errDisk) {
		t.Errorf("clearFailure = %v, want errDisk", err)
	}
	if err := store.appendBatch(ctx, "k", []transcript.Cue{{Text: "hi", From: 0, To: 100}}, 100); !errors.Is(err, errDisk) {
		t.Errorf("appendBatch = %v, want errDisk", err)
	}
}

func readProgressOrPanic(t *testing.T, store transcripts, key string) (ms int, err error) {
	t.Helper()
	defer func() {
		if failure := recover(); failure != nil {
			t.Fatalf("readProgress panicked: %v", failure)
		}
	}()
	return store.readProgress(t.Context(), key)
}

func TestNegativeSizeInTheStateStartsTheTranscriptOver(t *testing.T) {
	s := newScene(t)
	key := getLectureKey()
	s.store.WriteFile(key+".partial.jsonl", []byte(`{"text":"heard before\n","selector":{"t":[0,1]}}`+"\n"))
	s.store.WriteFile(key+".state.json", []byte(`{"ms":500,"size":-5}`))

	if ms, err := readProgressOrPanic(t, transcripts{store: s.store, format: transcriptjson.Codec{}}, key); ms != 0 || err != nil {
		t.Errorf("readProgress = (%d, %v), want (0, nil) for a state of negative size", ms, err)
	}
}

func TestPartialTranscriptShorterThanItsStateStartsTheTranscriptOver(t *testing.T) {
	s := newScene(t)
	key := getLectureKey()
	partial := []byte(`{"text":"heard before\n","selector":{"t":[0,1]}}` + "\n")
	s.store.WriteFile(key+".partial.jsonl", partial)
	s.store.WriteFile(key+".state.json", []byte(`{"ms":500,"size":`+strconv.Itoa(len(partial)*4)+`}`))

	if ms, err := readProgressOrPanic(t, transcripts{store: s.store, format: transcriptjson.Codec{}}, key); ms != 0 || err != nil {
		t.Errorf("readProgress = (%d, %v), want (0, nil) for a partial transcript of %d bytes and a state of %d", ms, err, len(partial), len(partial)*4)
	}
}
