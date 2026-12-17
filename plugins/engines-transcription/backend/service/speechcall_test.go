package service

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/hostclient"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribe"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribefile"
)

// longLecture is a model that hears 40 stretches of half a second in every recording, more than one batch
// of the transcription, each read as its number.
type longLecture struct{}

func (longLecture) Open(context.Context, []byte) (ports.Recording, error) { return longLecture{}, nil }

func (longLecture) Transcribe(_ context.Context, audio speech.Audio) (string, error) {
	return fmt.Sprintf("stretch %d", audio.From/500), nil
}

func (longLecture) GetDuration() int { return 40 * 500 }

func (longLecture) GetSegments(_ context.Context, from, count int) ([]speech.Audio, error) {
	var out []speech.Audio
	for start := 0; start < 40*500; start += 500 {
		if start < from {
			continue
		}
		out = append(out, speech.Audio{Samples: nil, From: start, To: start + 400})
		if count > 0 && len(out) == count {
			break
		}
	}
	return out, nil
}

func (longLecture) Close() error { return nil }

// transcribeLecture transcribes the lecture of a new vault with the model engines opens and returns the
// segments of its live transcript.
func transcribeLecture(t *testing.T, engines transcribe.Engines) []domain.TextSegment {
	t.Helper()
	vault := hosttest.New("Lectures")
	vault.WriteFile(lecture, lectureSound)
	store := vault.Store()
	texts := hosttest.NewTexts(vault.Vault().ID, transcribe.PluginID)
	texts.WriteFile(lecture, []byte(lectureSound))
	texts.SetStore(transcribe.PluginID, store)
	queue := hosttest.NewQueue()
	transcriber := transcribe.NewTranscriber(transcribe.Host{
		Runs:      newRunSet(),
		Files:     hostclient.NewFiles(func(id domain.VaultID) hostclient.VaultReader { return vault.With(id) }),
		GetFolder: func(id domain.VaultID) transcribe.Folder { return store.With(id) },
		GetTexts:  func(id domain.VaultID) host.TextVersions { return texts.With(id) },
		Queue:     queue,
		Format:    transcriptjson.Codec{},
	}, engines, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	defer transcriber.Close()
	requests := transcribe.NewRequests(transcriber, func(id domain.VaultID) transcribe.Vault { return vault.With(id) }, func(id domain.VaultID) host.TextVersions { return texts.With(id) })

	if _, err := requests.Create(t.Context(), vault.Vault().ID, lecture); err != nil {
		t.Fatal(err)
	}
	(&wire{queue: queue}).waitUntilNoTask(t)

	listing, err := texts.ListVersions(t.Context(), lecture)
	if err != nil || listing.Live == "" {
		t.Fatalf("the recording lists %+v (%v), want its transcript live", listing, err)
	}
	var segments []domain.TextSegment
	cursor := ""
	for {
		page, err := texts.ReadText(t.Context(), lecture, listing.Live, cursor)
		if err != nil {
			t.Fatal(err)
		}
		segments = append(segments, page.Segments...)
		if page.NextCursor == "" {
			return segments
		}
		cursor = page.NextCursor
	}
}

func TestATranscriptionThroughLocalParakeetWritesTheTranscriptOfTheModel(t *testing.T) {
	model := func(context.Context) (ports.Recognizer, error) { return longLecture{}, nil }
	provider := newProvider(transcribefile.New(model), func(what string, err error) { t.Errorf("%s: %v", what, err) })
	caller := llmtest.NewCaller(provider, connection.Call{ConnectionID: "local-parakeet/Local Parakeet", Type: "local-parakeet"})

	direct := transcribeLecture(t, model)
	called := transcribeLecture(t, newSpeechCall(caller))

	if len(called) != 40 || !slices.EqualFunc(called, direct, func(a, b domain.TextSegment) bool {
		return a.Text == b.Text && fmt.Sprint(a.Selector) == fmt.Sprint(b.Selector)
	}) {
		t.Errorf("through the connection the transcript is %+v, want the %d segments of the model %+v", called, len(direct), direct)
	}
}
