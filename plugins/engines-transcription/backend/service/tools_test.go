package service

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/recording"
)

func TestRegistryListsTranscriptCreateAsAWritingTool(t *testing.T) {
	w := newWire(t)

	listing, err := w.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	infos := listing.Tools
	if len(infos) != 1 || infos[0].GetName() != "transcript_create" {
		t.Fatalf("the registry lists %+v, want transcript_create alone", infos)
	}
	if infos[0].GetEffect() != tools.ReadWrite {
		t.Errorf("transcript_create has effect %v, want ReadWrite", infos[0].GetEffect())
	}
}

func TestTranscriptCreateRejectsACallWithoutAVault(t *testing.T) {
	w := newWire(t)

	res, err := w.registry.InvokeTool(t.Context(), tools.Call{
		VaultID: "", Name: "transcript_create", Arguments: []byte(`{"path":"` + lecture + `"}`),
	})

	if err != nil {
		t.Fatal(err)
	}
	if !res.GetResult().GetIsError() {
		t.Errorf("a call with no vault returned %q %s, want an error", res.GetResult().GetText(), res.GetResult().GetStructured())
	}
}

func TestTheTranscriptionToolHasItsInstructions(t *testing.T) {
	w := newWire(t)

	listing, err := w.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	sentences := getToolSentences(listing, "transcript_create")
	if len(sentences) == 0 {
		t.Fatal("transcript_create lists no instructions")
	}
	if !strings.Contains(strings.Join(sentences, " "), "transcript_create") {
		t.Errorf("no instruction of transcript_create names it: %q", sentences)
	}
	for _, sentence := range sentences {
		if !isOneSentence(sentence) {
			t.Errorf("an instruction of transcript_create is not one sentence: %q", sentence)
		}
	}
}

// The tool names the formats the decoder reads, so an agent does not call it on another file.
func TestTranscriptCreateNamesTheFormatsTheDecoderReads(t *testing.T) {
	w := newWire(t)

	listing, err := w.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	formats := recording.JoinFormatNames()
	for _, info := range listing.Tools {
		if info.GetName() != "transcript_create" {
			continue
		}
		if !strings.Contains(info.GetDescription(), formats) {
			t.Errorf("the description of transcript_create does not name %s: %q", formats, info.GetDescription())
		}
		if !strings.Contains(strings.Join(info.Instructions, " "), formats) {
			t.Errorf("no instruction of transcript_create names %s: %q", formats, info.Instructions)
		}
	}
}
