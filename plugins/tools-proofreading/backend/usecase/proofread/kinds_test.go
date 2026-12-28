package proofread

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/domain/numbered"
	selectorcodec "github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/adapter/selector"
)

func TestGetProofreadKindsAcceptsEveryKind(t *testing.T) {
	got := slices.Sorted(maps.Keys(GetProofreadKinds()))
	want := []domain.TextKind{"*"}
	if !slices.Equal(got, want) {
		t.Errorf("kinds %v, want %v", got, want)
	}
}

func encodeSelector(t *testing.T, selector numbered.Selector) domain.Selector {
	t.Helper()
	encoded, err := selectorcodec.Codec{}.Write(selector)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestProofreadReadsTheKindsItIsGiven(t *testing.T) {
	s := newScene(t)
	s.run.kinds = map[domain.TextKind]bool{"subtitle": true}
	cue := encodeSelector(t, numbered.Selector{T: []float64{0, 1}})
	subtitle := domain.TextVersion{Path: talkPath, PluginID: speechID, Key: "subtitle", Kind: "subtitle"}
	s.texts.AddLiveVersion(subtitle, []domain.TextSegment{
		{Text: "a flywheel spinnig\n", Selector: cue},
	})
	scan := s.addScan(t)
	s.model.script = func(prompt string) string {
		return getRows(prompt, func(_, text string) string { return strings.ReplaceAll(text, "spinnig", "spinning") })
	}

	if _, err := s.run.Proofread(t.Context(), Request{Path: talkPath, Source: subtitle.GetID()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.run.Proofread(t.Context(), Request{Path: scanPath, Source: scan.GetID()}); !errors.As(err, new(*kindError)) {
		t.Errorf("a recognition outside the kinds: got %v, want an unsupported kind", err)
	}

	if got, want := s.readPutText(t), `{"text":"a flywheel spinning\n","selector":{"t":[0,1]}}`+"\n"; got != want {
		t.Errorf("the corrected text is %s, want %s", got, want)
	}
	if instruction := s.model.instructions[0]; instruction != numbered.SpeechInstruction {
		t.Errorf("timed text was not asked about as speech: %q", instruction)
	}
}
