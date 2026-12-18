//go:build numen_debug

package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/model"
)

// closeErrors keeps the failures to close a model the holder reports.
type closeErrors struct{ errs []error }

func (c *closeErrors) ReportCloseError(err error) { c.errs = append(c.errs, err) }

func TestAMockRunTranscribesWithTheMockEngine(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, hostcall.RunModeMock)
	reported := &closeErrors{}
	holder := model.NewHolder(settings.NewDefaultConfig(), chooseOpener(newOpener(engine.NewRuntime(), nil, nil)), reported)

	recognizer, err := holder.GetRecognizer(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	heard, err := recognizer.Open(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	segments, err := heard.GetSegments(t.Context(), 0, 16)
	if err != nil || len(segments) != 1 || segments[0].From != 0 || segments[0].To != 1000 {
		t.Fatalf("GetSegments = %+v, %v, want the one stretch the mock engine hears", segments, err)
	}
	words, err := recognizer.Transcribe(t.Context(), segments[0])
	if err != nil || words != "Mock transcribed text for automated test." {
		t.Errorf("Transcribe = %q, %v", words, err)
	}
	if err := heard.Close(); err != nil {
		t.Error(err)
	}
	if err := holder.Close(); err != nil || len(reported.errs) != 0 {
		t.Errorf("Close() = %v with reported %v", err, reported.errs)
	}
}

func TestListOneModelInMockRun(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, hostcall.RunModeMock)

	items, err := listModels(t.Context(), "lecture.wav")
	if err != nil || len(items) != 1 || items[0].ID != settings.NewDefaultConfig().Model.Name {
		t.Fatalf("listModels = %+v, %v, want one item for the mock recognizer", items, err)
	}
}
