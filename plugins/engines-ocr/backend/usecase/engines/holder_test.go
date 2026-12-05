package engines

import (
	"context"
	"errors"
	"image"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/scan"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/ports"
)

type silentReporter struct{}

func (silentReporter) ReportCloseError(error) {}

func newHolder(open Opener) *Holder {
	return NewHolder(settings.NewDefaultConfig(), open, silentReporter{})
}

// opened counts the recognizers a factory opened and the ones closed.
type opened struct {
	opened, closed int
}

func (o *opened) open(context.Context, settings.Config) (Recognizer, error) {
	o.opened++
	return closing{o: o}, nil
}

// fakeRecognizer reads no page.
type fakeRecognizer struct{}

func (fakeRecognizer) Close() error { return nil }

func (fakeRecognizer) GetRecognitionModel() scan.Model { return scan.Model{} }

func (fakeRecognizer) Recognize(context.Context, image.Image) ([]scan.Block, error) {
	return nil, nil
}

type closing struct {
	fakeRecognizer
	o *opened
}

func (c closing) Close() error {
	c.o.closed++
	return nil
}

func TestUpdateConfigReopensEngine(t *testing.T) {
	o := &opened{}
	models := newHolder(o.open)
	first, err := models.GetEngine(t.Context())
	if err != nil || first == nil {
		t.Fatalf("first getEngine: %v, %v", first, err)
	}
	second, err := models.GetEngine(t.Context())
	if err != nil || second == nil || o.opened != 1 {
		t.Fatalf("cached getEngine: %v, %v, opened %d", second, err, o.opened)
	}
	closeEngines(t, first, second)

	models.UpdateSettings(map[string]string{"dpi": "1"})
	if models.cfg.Recognize.DPI != 1 || o.closed != 1 {
		t.Fatalf("config %+v, %d closed; want DPI 1 and the recognizer closed", models.cfg.Recognize, o.closed)
	}
	eng, err := models.GetEngine(t.Context())
	if err != nil || eng == nil || o.opened != 2 {
		t.Fatalf("reopened after DPI change: %v, %v, opened %d", eng, err, o.opened)
	}
	closeEngines(t, eng)

	models.UpdateSettings(map[string]string{"dpi": "450", "model": "custom", "customModelPath": "/opt/models/rec.onnx"})
	if models.cfg.Recognize.DPI != 450 || models.cfg.Recognize.Path != "/opt/models/rec.onnx" || o.closed != 2 {
		t.Fatalf("config %+v, %d closed; want the new settings and the recognizer closed", models.cfg.Recognize, o.closed)
	}
	for _, invalid := range []string{"-100", "0", "not-a-number"} {
		models.UpdateSettings(map[string]string{"dpi": invalid, "model": "custom", "customModelPath": "/opt/models/rec.onnx"})
		if models.cfg.Recognize.DPI != 450 {
			t.Errorf("a resolution of %q set it to %d", invalid, models.cfg.Recognize.DPI)
		}
	}
	eng, err = models.GetEngine(t.Context())
	if err != nil || eng == nil || o.opened != 3 {
		t.Fatalf("%d opened (%v), want the recognizer opened again", o.opened, err)
	}
	closeEngines(t, eng)
	models.UpdateSettings(map[string]string{"dpi": "450", "model": "custom", "customModelPath": "/opt/models/rec.onnx"})
	if o.closed != 2 {
		t.Fatalf("%d closed: an unchanged setting closed the recognizer", o.closed)
	}
	if err := models.Close(); err != nil || o.closed != 3 {
		t.Fatalf("%d closed (%v): close did not close the recognizer", o.closed, err)
	}
}

func closeEngines(t *testing.T, engines ...ports.Recognizer) {
	t.Helper()
	for _, engine := range engines {
		if err := engine.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGetEngineReturnsOpenError(t *testing.T) {
	models := newHolder(func(context.Context, settings.Config) (Recognizer, error) {
		return nil, errors.New("no models")
	})
	if _, err := models.GetEngine(t.Context()); err == nil {
		t.Fatal("a recognizer that could not open was opened")
	}
}

// The recognizer opens with the model the settings name, and the paths of a custom model only
// while the custom model is chosen.
func TestTheRecognizerOpensWithTheModelOfTheSettings(t *testing.T) {
	var got settings.Config
	models := newHolder(func(_ context.Context, cfg settings.Config) (Recognizer, error) {
		got = cfg
		return fakeRecognizer{}, nil
	})
	for _, tc := range []struct {
		values     map[string]string
		model      string
		path, dict string
	}{
		{map[string]string{"model": "pp-ocrv5-eslav"}, "rec-pp-ocrv5-eslav", "", ""},
		{map[string]string{"model": "custom", "customModelPath": "/m/rec.onnx", "customDictPath": "/m/dict.txt"}, settings.RecognizerCustom, "/m/rec.onnx", "/m/dict.txt"},
		{map[string]string{"model": "pp-ocrv6-tiny"}, "rec-pp-ocrv6-tiny", "", ""},
		{map[string]string{"model": "tesseract"}, "rec-pp-ocrv6-tiny", "", ""},
	} {
		models.UpdateSettings(tc.values)
		if _, err := models.GetEngine(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got.Recognize.Name != tc.model || got.Recognize.Path != tc.path || got.Recognize.Dict != tc.dict {
			t.Errorf("settings %v: opened %+v", tc.values, got.Recognize)
		}
	}
}

func TestCustomModelFilesAreReadFromTheCamelCaseKeys(t *testing.T) {
	models := newHolder((&opened{}).open)
	models.UpdateSettings(map[string]string{
		"model": "custom", "customModelPath": "/m/rec.onnx", "customDictPath": "/m/dict.txt",
	})

	got := models.cfg.Recognize
	if got.Path != "/m/rec.onnx" || got.Dict != "/m/dict.txt" {
		t.Errorf("model path %q and dictionary %q, want /m/rec.onnx and /m/dict.txt", got.Path, got.Dict)
	}
}

func TestCustomModelFilesAreNotReadFromTheSnakeCaseKeys(t *testing.T) {
	models := newHolder((&opened{}).open)
	models.UpdateSettings(map[string]string{
		"model": "custom", "custom_model_path": "/m/rec.onnx", "custom_dict_path": "/m/dict.txt",
	})

	got := models.cfg.Recognize
	if got.Path != "" || got.Dict != "" {
		t.Errorf("model path %q and dictionary %q, want none", got.Path, got.Dict)
	}
}

func TestTheRecognizerIsNotOpenedBeforeTheFirstPageIsRead(t *testing.T) {
	o := &opened{}
	models := newHolder(o.open)

	models.UpdateSettings(map[string]string{"model": "pp-ocrv5-latin"})

	if o.opened != 0 {
		t.Errorf("the recognizer was opened %d times before a page was read", o.opened)
	}
}

func TestAnOpenThatFailedForMissingFilesIsTriedAgainAtTheNextPage(t *testing.T) {
	filesArrived := false
	models := newHolder(func(context.Context, settings.Config) (Recognizer, error) {
		if !filesArrived {
			return nil, errors.New("model pp-ocr-det.onnx not found")
		}
		return fakeRecognizer{}, nil
	})
	if _, err := models.GetEngine(t.Context()); err == nil {
		t.Fatal("the open succeeded without the files")
	}

	filesArrived = true
	engine, err := models.GetEngine(t.Context())

	if err != nil || engine == nil {
		t.Errorf("GetEngine() after the files arrived = %v, %v", engine, err)
	}
}

type failingCloseRecognizer struct {
	fakeRecognizer
	err error
}

func (f failingCloseRecognizer) Close() error { return f.err }

type recordingReporter struct {
	errs []error
}

func (r *recordingReporter) ReportCloseError(err error) {
	r.errs = append(r.errs, err)
}

func TestUpdateSettingsReportsCloseError(t *testing.T) {
	closeErr := errors.New("session close failed")
	reporter := &recordingReporter{}
	models := NewHolder(settings.NewDefaultConfig(), func(context.Context, settings.Config) (Recognizer, error) {
		return failingCloseRecognizer{err: closeErr}, nil
	}, reporter)

	engine, err := models.GetEngine(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Close(); err != nil {
		t.Fatal(err)
	}
	models.UpdateSettings(map[string]string{"dpi": "450"})

	if len(reporter.errs) != 1 || !errors.Is(reporter.errs[0], closeErr) {
		t.Fatalf("reported close errors = %v, want [%v]", reporter.errs, closeErr)
	}
}

// blockingRecognizer holds Recognize until release is closed and records whether it was closed meanwhile.
type blockingRecognizer struct {
	started, release chan struct{}
	closed           atomic.Bool
	closedDuringRun  atomic.Bool
}

func (b *blockingRecognizer) Close() error {
	b.closed.Store(true)
	return nil
}

func (b *blockingRecognizer) GetRecognitionModel() scan.Model { return scan.Model{} }

func (b *blockingRecognizer) Recognize(context.Context, image.Image) ([]scan.Block, error) {
	close(b.started)
	<-b.release
	b.closedDuringRun.Store(b.closed.Load())
	return nil, nil
}

func TestUpdateSettingsKeepsARecognizerInUseOpen(t *testing.T) {
	running := &blockingRecognizer{started: make(chan struct{}), release: make(chan struct{})}
	var openedWith []settings.Config
	models := newHolder(func(_ context.Context, cfg settings.Config) (Recognizer, error) {
		openedWith = append(openedWith, cfg)
		if len(openedWith) == 1 {
			return running, nil
		}
		return fakeRecognizer{}, nil
	})
	engine, err := models.GetEngine(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() {
		_, err := engine.Recognize(t.Context(), nil)
		done <- err
	}()
	<-running.started

	models.UpdateSettings(map[string]string{"dpi": "601"})
	close(running.release)
	if err := <-done; err != nil {
		t.Fatalf("Recognize() = %v", err)
	}
	if running.closed.Load() {
		t.Fatal("the replaced recognizer closed while its holder still held it")
	}
	if err := engine.Close(); err != nil {
		t.Fatal(err)
	}

	if running.closedDuringRun.Load() {
		t.Fatal("UpdateSettings closed the recognizer while Recognize was running on it")
	}
	if !running.closed.Load() {
		t.Fatal("the replaced recognizer stayed open after its holder closed it")
	}
	if _, err := models.GetEngine(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(openedWith) != 2 || openedWith[1].Recognize.DPI != 601 {
		t.Fatalf("opened with %+v, want a second recognizer opened at 601 DPI", openedWith)
	}
}
