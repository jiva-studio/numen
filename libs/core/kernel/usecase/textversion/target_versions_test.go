package textversion_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func (s *scene) listTargetVersions(t *testing.T) []plugin.TargetVersion {
	t.Helper()
	got, err := s.versions.Texts.ListTargetVersions(t.Context(), s.vault, scanPath)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTargetVersionsMarkTheSourceOfTheLiveVersionValid(t *testing.T) {
	s := newScene(t)
	s.runEntry(t, ocr)
	s.runEntry(t, proofreader)

	got := s.listTargetVersions(t)

	want := []plugin.TargetVersion{
		{Kind: string(kindRecognition), PluginID: ocr, IsLive: false, IsValid: true},
		{Kind: string(kindRecognition), PluginID: proofreader, IsLive: true, IsValid: true},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("versions %+v, want %+v", got, want)
	}
}

func TestAFileThatChangedHasNoVersionsOfItsOldContent(t *testing.T) {
	s := newScene(t)
	s.runEntry(t, ocr)
	s.files[scanPath] = []byte("%PDF scan, second printing")

	got := s.listTargetVersions(t)

	if len(got) != 0 {
		t.Errorf("versions %+v, want none", got)
	}
}

const (
	recordingPath = "recordings/interview.mp3"
	transcriber   = "md.numen.engines.transcription"
)

func (s *scene) putFirstBatch(t *testing.T) (domain.TextVersion, plugin.TextPut) {
	t.Helper()
	s.plugins.all = append(s.plugins.all, transcriber)
	raw := []byte("recording")
	s.files[recordingPath] = raw
	hash := domain.HashContent(raw)
	put := plugin.TextPut{
		Path: recordingPath, Key: hash, Kind: "transcript", InputHash: hash, InputSize: int64(len(raw)),
		IsPartial: true, Segments: make([]domain.TextSegment, 16),
	}
	for i := range put.Segments {
		put.Segments[i] = domain.TextSegment{Text: "word "}
	}
	first, err := s.versions.PutVersion(t.Context(), s.vault, transcriber, put)
	if err != nil {
		t.Fatal(err)
	}
	put.KeptSegmentCount = len(put.Segments)
	put.Segments = []domain.TextSegment{{Text: "end"}}
	return first, put
}

func (s *scene) requireLiveTranscript(t *testing.T, wantText string) {
	t.Helper()
	got, err := s.versions.Texts.ListTargetVersions(t.Context(), s.vault, recordingPath)
	want := plugin.TargetVersion{Kind: "transcript", PluginID: transcriber, IsLive: true, IsValid: true}
	if err != nil || len(got) != 1 || got[0] != want {
		t.Fatalf("target versions = %+v, %v, want the live transcript", got, err)
	}
	s.requireLiveText(t, recordingPath, wantText)
}

func TestTheFirstBatchStaysLiveUntilTheSecondBatchIsRecorded(t *testing.T) {
	s, broken := newFaultyScene(t)
	_, second := s.putFirstBatch(t)
	broken.fail("save version")

	if _, err := s.versions.PutVersion(t.Context(), s.vault, transcriber, second); !errors.Is(err, errBroken) {
		t.Fatalf("saving the second batch returned %v, want the index failure", err)
	}
	s.requireLiveTranscript(t, strings.Repeat("word ", 16))
}

func TestThePaletteFindsTheTranscriptWhenTheSecondBatchReplacesTheFirstDuringTheRead(t *testing.T) {
	s, files := newFaultyScene(t)
	first, second := s.putFirstBatch(t)
	files.beforeReadRecord = func(ctx context.Context, name string) error {
		if name != first.File {
			return nil
		}
		_, err := s.versions.PutVersion(ctx, s.vault, transcriber, second)
		return err
	}

	s.requireLiveTranscript(t, strings.Repeat("word ", 16)+"end")
}

func TestThePaletteChecksAMissingPartialFileOnlyTwice(t *testing.T) {
	s, files := newFaultyScene(t)
	s.putFirstBatch(t)
	reads := 0
	files.beforeReadRecord = func(context.Context, string) error {
		reads++
		if reads > 2 {
			t.Fatal("the palette kept reading a missing file")
		}
		return textdomain.ErrNoText
	}

	versions, err := s.versions.Texts.ListTargetVersions(t.Context(), s.vault, recordingPath)

	if err != nil || len(versions) != 1 || versions[0].IsLive || reads != 2 {
		t.Errorf("versions = %+v, err = %v, reads = %d, want no live version after two reads", versions, err, reads)
	}
}
