package service

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/recognition"
)

func (s *toolFixture) invoke(t *testing.T, vault, path string) *tools.CallResponse {
	t.Helper()
	res, err := s.registry.InvokeTool(t.Context(), tools.Call{
		VaultID: vault, Name: "recognition_create", Arguments: []byte(`{"path":"` + path + `"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (s *toolFixture) checkAnswer(t *testing.T, want string) {
	t.Helper()
	result := s.invoke(t, "Physics", scanPath).GetResult()
	if got := string(result.GetStructured()); result.GetIsError() || got != want {
		t.Errorf("recognition_create answered %s %s, want %s", result.GetText(), got, want)
	}
}

func TestRegistryListsRecognitionCreateAsAWritingTool(t *testing.T) {
	s := newToolFixture(t)

	listing, err := s.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	infos := listing.Tools
	if len(infos) != 1 || infos[0].GetName() != "recognition_create" {
		t.Fatalf("the registry lists %+v, want recognition_create alone", infos)
	}
	if infos[0].GetEffect() != tools.ReadWrite {
		t.Errorf("recognition_create has effect %v, want ReadWrite", infos[0].GetEffect())
	}
}

func TestRecognitionCreateAnswersWithTheStateOfTheRecognition(t *testing.T) {
	s := newToolFixture(t)

	s.checkAnswer(t, `{"taskId":"recognize:Physics:books/scan.pdf","path":"books/scan.pdf","state":"started"}`)
	s.waitUntilStarted(t)
	s.checkAnswer(t, `{"taskId":"recognize:Physics:books/scan.pdf","path":"books/scan.pdf","state":"running"}`)
	close(s.recognizer.release)
	s.launcher.Close()

	if puts := s.space.Texts.ListPuts(); len(puts) != 1 || puts[0].Path != scanPath {
		t.Errorf("the versions put are %+v, want that of the scan", puts)
	}
	version := domain.TextVersion{Path: scanPath, PluginID: PluginID, Key: recognition.VersionKey}
	s.space.Texts.SetVersions(scanPath, version.GetID(), version)
	s.checkAnswer(t, `{"taskId":"recognize:Physics:books/scan.pdf","path":"books/scan.pdf","state":"done","version":"`+string(version.GetID())+`"}`)
}

func TestRecognitionCreateAnswersWithTheErrorOfTheRequest(t *testing.T) {
	s := newToolFixture(t)

	for _, tc := range []struct{ vault, path, want string }{
		{"Physics", "books/missing.pdf", "books/missing.pdf: the file is not found"},
		{"", scanPath, "the call names no vault"},
	} {
		result := s.invoke(t, tc.vault, tc.path).GetResult()
		if !result.GetIsError() || !strings.Contains(result.GetText(), tc.want) {
			t.Errorf("recognition_create of %q in %q answered %q, want the error %s", tc.path, tc.vault, result.GetText(), tc.want)
		}
	}
}

func TestTheRecognitionToolHasItsInstructions(t *testing.T) {
	s := newToolFixture(t)

	listing, err := s.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	sentences := getToolSentences(listing, "recognition_create")
	if len(sentences) == 0 {
		t.Fatal("recognition_create lists no instructions")
	}
	if !strings.Contains(strings.Join(sentences, " "), "recognition_create") {
		t.Errorf("no instruction of recognition_create names it: %q", sentences)
	}
	for _, sentence := range sentences {
		if !isOneSentence(sentence) {
			t.Errorf("an instruction of recognition_create is not one sentence: %q", sentence)
		}
	}
}
