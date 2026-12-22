package transcribe

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
)

// liveCheckedFolder checks after every change of the folder, except an append, that the recording has a
// live version once one is recorded.
type liveCheckedFolder struct {
	Folder
	check func(ctx context.Context, change string)
}

func (f liveCheckedFolder) Write(ctx context.Context, name string, content []byte) error {
	err := f.Folder.Write(ctx, name, content)
	f.check(ctx, "write "+name)
	return err
}

func (f liveCheckedFolder) Rename(ctx context.Context, from, to string) error {
	err := f.Folder.Rename(ctx, from, to)
	f.check(ctx, "rename "+from+" to "+to)
	return err
}

func (f liveCheckedFolder) Delete(ctx context.Context, name string) error {
	err := f.Folder.Delete(ctx, name)
	f.check(ctx, "delete "+name)
	return err
}

func TestTheTranscriptStaysLiveWhileTheRunEnds(t *testing.T) {
	s := newScene(t)
	s.model.segments = s.model.segments[:1]
	folder := liveCheckedFolder{Folder: s.store, check: func(ctx context.Context, change string) {
		listing, err := s.texts.ListVersions(ctx, lecture)
		if err != nil {
			t.Error(err)
		}
		if len(listing.Versions) > 0 && listing.Live == "" {
			t.Errorf("the recording has no live version after %s", change)
		}
	}}
	s.transcriber.transcription.getFolder = foldersOf(folder)

	s.transcribe(t)

	version, text := s.readLiveVersionAndText(t)
	if version.File != getFileName(getLectureKey()) || text != "first words\n" {
		t.Errorf("the live version is %q in %s, want the whole transcript", text, version.File)
	}
}

func TestARunDeletesThePartialTranscriptAnInterruptedRunLeft(t *testing.T) {
	s := newScene(t)
	key := getLectureKey()
	store := transcripts{store: s.store, format: transcriptjson.Codec{}}
	cues := []transcript.Cue{{Text: "heard before", From: 0, To: 1000}}
	if err := store.appendBatch(t.Context(), key, cues, 1000); err != nil {
		t.Fatal(err)
	}
	if _, err := s.texts.PutVersion(t.Context(), host.TextPut{
		Path: lecture, Key: key, Kind: textKind, InputHash: domain.HashContent([]byte(lectureSound)), File: getPartialName(key),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.writeWhole(t.Context(), key); err != nil {
		t.Fatal(err)
	}

	s.transcribe(t)

	if names := s.listFolder(t); len(names) != 1 || names[0] != getFileName(key) {
		t.Errorf("the folder holds %v, want only the whole transcript", names)
	}
	if version, text := s.readLiveVersionAndText(t); version.File != getFileName(key) || text != "heard before\n" {
		t.Errorf("the live version is %q in %s, want the whole transcript", text, version.File)
	}
}
