package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/transcribe"
)

// subtitlesPluginID is another plugin that makes text versions of recordings.
const subtitlesPluginID = "md.numen.example.subtitles"

// putSubtitles puts a text version of the subtitles plugin for the lecture, in a file named as the plugin names its
// transcripts, made from the source or from the recording itself for an empty source.
func (w *transcription) putSubtitles(t *testing.T, key string, source domain.TextVersion) domain.TextVersion {
	t.Helper()
	file := key + ".jsonl"
	segments := []domain.TextSegment{{Text: "The tide turns at noon.\n", Heading: "", Selector: ""}}
	if err := host.WriteText(t.Context(), w.texts.GetStore(subtitlesPluginID), file, segments); err != nil {
		t.Fatal(err)
	}
	put := host.TextPut{
		Path: lecture, Key: key, Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: "transcript",
		InputHash: domain.HashContent([]byte(lectureSound)), File: file,
	}
	if source.Key != "" {
		put.Source, put.InputHash = source.GetID(), source.TextHash
	}
	version, err := w.texts.UsePlugin(subtitlesPluginID).PutVersion(t.Context(), put)
	if err != nil {
		t.Fatal(err)
	}
	return version
}

func TestARecordingWhoseLiveTextIsTheSubtitlesOfAnotherPluginIsTranscribed(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.putSubtitles(t, "subtitles", domain.TextVersion{})

	outcome, err := w.transcriber.Create(t.Context(), w.vault.Vault().ID, lecture)
	if err != nil || outcome.State != transcribe.StateStarted {
		t.Fatalf("transcript_create answered %+v (%v), want a started transcription", outcome, err)
	}
	w.waitUntilNoRun(t, lecture)

	if sent := w.stand.ListListenRequests(); len(sent) != 1 {
		t.Errorf("the server got %d recordings, want one", len(sent))
	}
}

func TestARecordingWhoseLiveTextIsMadeFromItsTranscriptIsDone(t *testing.T) {
	w := newTranscription(t, "session-1")
	w.transcribe(t, lecture)
	w.waitUntilNoRun(t, lecture)
	transcript, _ := w.readLiveTranscript(t, lecture)
	edited := w.putSubtitles(t, "edited", transcript)

	outcome, err := w.transcriber.Create(t.Context(), w.vault.Vault().ID, lecture)

	if err != nil || outcome.State != transcribe.StateDone || outcome.Version != edited.GetID() {
		t.Errorf("transcript_create answered %+v (%v), want done with the edited version %s", outcome, err, edited.GetID())
	}
	if sent := w.stand.ListListenRequests(); len(sent) != 1 {
		t.Errorf("the server got %d recordings, want one", len(sent))
	}
}

func TestARecordingWhoseLiveTextIsAnotherTextOfThisPluginIsTranscribed(t *testing.T) {
	w := newTranscription(t, "session-1")
	segments := []domain.TextSegment{{Text: "A lecture on the tides.\n", Heading: "", Selector: ""}}
	if err := host.WriteText(t.Context(), w.texts.GetStore(transcribe.PluginID), "summary.md", segments); err != nil {
		t.Fatal(err)
	}
	if _, err := w.texts.PutVersion(t.Context(), host.TextPut{
		Path: lecture, Key: "summary", Source: "", SourceProperty: domain.TextSourceProperty{}, Kind: "summary",
		InputHash: domain.HashContent([]byte(lectureSound)), File: "summary.md",
	}); err != nil {
		t.Fatal(err)
	}

	outcome, err := w.transcriber.Create(t.Context(), w.vault.Vault().ID, lecture)

	if err != nil || outcome.State != transcribe.StateStarted {
		t.Errorf("transcript_create answered %+v (%v), want a started transcription", outcome, err)
	}
	w.waitUntilNoRun(t, lecture)
}
