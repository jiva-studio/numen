package service

import (
	"context"
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/scan"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/engines"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/recognition"
)

// atlasPath is the three-page scan whose third page cannot be drawn, so the run stops and keeps its record.
const atlasPath = "maps/atlas.pdf"

var errTornPage = errors.New("the third page of the atlas is torn")

// atlasDoc draws each page as wide in pixels as the resolution it is drawn at.
type atlasDoc struct{}

func (atlasDoc) GetPageCount() int  { return 3 }
func (atlasDoc) HasTextLayer() bool { return false }
func (atlasDoc) Close() error       { return nil }

func (atlasDoc) RenderPage(index, dpi int) (image.Image, error) {
	if index == 2 {
		return nil, errTornPage
	}
	return image.NewGray(image.Rect(0, 0, dpi, 1)), nil
}

type atlasDocs struct{}

func (atlasDocs) Prepare(func(error)) {}

func (atlasDocs) Open(string, []byte) (recognition.Document, error) { return atlasDoc{}, nil }

// pageRead is one page a recognizer read: the model of the recognizer and the width of the page drawn.
type pageRead struct {
	model scan.Model
	width int
}

// modelRecognizer reads each page as the name of its model and logs the read. The first page it
// reads runs onFirstRead.
type modelRecognizer struct {
	model       scan.Model
	reads       *[]pageRead
	onFirstRead func()
}

func (r *modelRecognizer) Close() error { return nil }

func (r *modelRecognizer) GetRecognitionModel() scan.Model { return r.model }

func (r *modelRecognizer) Recognize(_ context.Context, page image.Image) ([]scan.Block, error) {
	*r.reads = append(*r.reads, pageRead{model: r.model, width: page.Bounds().Dx()})
	if r.onFirstRead != nil {
		onFirstRead := r.onFirstRead
		r.onFirstRead = nil
		onFirstRead()
	}
	return []scan.Block{{Text: r.model.Recognizer, IsHeading: false, Boxes: nil}}, nil
}

// runChangingSettings recognizes the atlas while the settings change to values once the first page
// is read, and returns the pages read and the progress record the stopped run kept.
func runChangingSettings(t *testing.T, values map[string]string) ([]pageRead, *progress.Record) {
	t.Helper()
	vault := hosttest.New("Physics")
	vault.WriteFile(atlasPath, "atlas scan")
	var reads []pageRead
	var holder *engines.Holder
	opened := 0
	holder = engines.NewHolder(settings.NewDefaultConfig(), func(_ context.Context, cfg settings.Config) (engines.Recognizer, error) {
		opened++
		r := &modelRecognizer{model: scan.Model{Layout: "", Recognizer: cfg.Recognize.Name, DPI: cfg.Recognize.GetDPI(), From: ""}, reads: &reads, onFirstRead: nil}
		if opened == 1 {
			r.onFirstRead = func() { holder.UpdateSettings(values) }
		}
		return r, nil
	}, noopCloseReporter{})
	recognitions, err := recognition.New(recognition.Host{
		GetVault:  func(id domain.VaultID) recognition.Files { return vault.With(id) },
		Store:     foldersOf(vault.Store()),
		GetTexts:  func(id domain.VaultID) host.TextVersions { return hosttest.NewTexts(id, PluginID) },
		Queue:     hosttest.NewQueue(),
		Documents: atlasDocs{},
		Report:    nil,
	}, holder.GetEngine)
	if err != nil {
		t.Fatal(err)
	}
	runEnd, started, err := recognitions.Start(t.Context(), recognition.Request{Vault: "Physics", Path: atlasPath, IsUserStarted: true})
	if err != nil || !started {
		t.Fatalf("start the recognition of %s: %v, started %v", atlasPath, err, started)
	}
	select {
	case <-runEnd:
	case <-time.After(callDeadline):
		t.Fatalf("the recognition of %s did not end within %v", atlasPath, callDeadline)
	}
	raw, err := vault.Store().With("Physics").Read(t.Context(), progress.GetRecordName(atlasPath))
	if err != nil {
		t.Fatalf("read the progress record of %s: %v", atlasPath, err)
	}
	rec, err := progress.ParseRecord(raw)
	if err != nil {
		t.Fatal(err)
	}
	return reads, rec
}

func TestTheProgressRecordNamesTheModelOfEveryPageItKeepsAfterAModelChange(t *testing.T) {
	_, rec := runChangingSettings(t, map[string]string{"model": "pp-ocrv5-greek"})
	if len(rec.Pages) == 0 {
		t.Fatalf("the record of %s keeps no page", atlasPath)
	}
	for index, page := range rec.Pages {
		var text strings.Builder
		for _, part := range page {
			text.WriteString(part.Text)
		}
		model := strings.TrimSpace(text.String())
		if !strings.Contains(rec.Recipe, model) {
			t.Errorf("page %d was read by %s, but the record names the recipe %q", index+1, model, rec.Recipe)
		}
	}
}

func TestEveryPageIsDrawnAtTheResolutionOfTheRecognizerThatReadsItAfterADPIChange(t *testing.T) {
	reads, _ := runChangingSettings(t, map[string]string{"dpi": "150"})
	if len(reads) < 2 {
		t.Fatalf("%d pages read, want both pages before the torn one", len(reads))
	}
	for index, read := range reads {
		if read.width != read.model.DPI {
			t.Errorf("page %d was drawn at %d dpi and read by %s at %d dpi", index+1, read.width, read.model.Recognizer, read.model.DPI)
		}
	}
}
