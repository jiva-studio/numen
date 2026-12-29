package recognition

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/scan"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/ports"
)

const (
	pluginID     = "md.numen.engines.ocr"
	book         = "books/scan.pdf"
	bookContent  = "%PDF the bytes of a scanned book"
	bookTask     = "recognize:Physics:books/scan.pdf"
	bookRecipe   = "a test|layout|lines|72"
	workDeadline = time.Minute
)

var errBoom = errors.New("boom")

func getBookRecordName() string { return progress.GetRecordName(book) }

// getTextLines returns the segments as JSON, one a line.
func getTextLines(t *testing.T, segments []domain.TextSegment) string {
	t.Helper()
	var lines strings.Builder
	for _, segment := range segments {
		line, err := json.Marshal(struct {
			Text     string          `json:"text"`
			Heading  string          `json:"heading,omitempty"`
			Selector json.RawMessage `json:"selector"`
		}{segment.Text, segment.Heading, json.RawMessage(segment.Selector)})
		if err != nil {
			t.Fatal(err)
		}
		lines.Write(append(line, '\n'))
	}
	return lines.String()
}

func (s *scene) getPutLines(t *testing.T) string {
	t.Helper()
	puts := s.space.Texts.ListPuts()
	if len(puts) == 0 {
		t.Fatal("no version was put")
	}
	return getTextLines(t, puts[len(puts)-1].Segments)
}

// drawnScans opens every file as a document of the pages, each drawn as a square of 200 pixels.
type drawnScans struct {
	mu         sync.Mutex
	pages      int
	prepares   int
	drawnAt    []int
	closes     int
	prepareErr error
	openErr    error
	drawErr    error
	closeErr   error
}

func (d *drawnScans) Prepare(report func(error)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.prepares++
	if d.prepareErr != nil {
		report(d.prepareErr)
	}
}

func (d *drawnScans) getPrepareCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.prepares
}

func (d *drawnScans) Open(string, []byte) (Document, error) {
	if d.openErr != nil {
		return nil, d.openErr
	}
	return drawnScan{scans: d}, nil
}

type drawnScan struct {
	scans *drawnScans
}

func (d drawnScan) GetPageCount() int { return d.scans.pages }
func (drawnScan) HasTextLayer() bool  { return false }

func (d drawnScan) RenderPage(_, dpi int) (image.Image, error) {
	d.scans.mu.Lock()
	defer d.scans.mu.Unlock()
	d.scans.drawnAt = append(d.scans.drawnAt, dpi)
	return image.NewGray(image.Rect(0, 0, 200, 200)), d.scans.drawErr
}

func (d drawnScan) Close() error {
	d.scans.mu.Lock()
	defer d.scans.mu.Unlock()
	d.scans.closes++
	return d.scans.closeErr
}

// readModel reads a heading and two lines, in the top and the bottom half, on every page, or nothing when it is
// blank. onRecognize is called before a page is read and its error is returned.
type readModel struct {
	mu          sync.Mutex
	isBlank     bool
	reads       int
	closes      int
	onRecognize func(ctx context.Context) error
	closeErr    error
}

func (m *readModel) GetRecognitionModel() scan.Model {
	return scan.Model{Layout: "layout", Recognizer: "lines", DPI: 72, From: "a test"}
}

func (m *readModel) Recognize(ctx context.Context, _ image.Image) ([]scan.Block, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.reads++
	m.mu.Unlock()
	if m.onRecognize != nil {
		if err := m.onRecognize(ctx); err != nil {
			return nil, err
		}
	}
	if m.isBlank {
		return nil, nil
	}
	return []scan.Block{
		{Label: "doc_title", Text: "Heading", IsHeading: true},
		{Label: "text", Text: "line one line two", Boxes: []scan.Box{
			{Rect: image.Rect(0, 0, 200, 100), Range: scan.ByteRange{Start: 0, End: 8}},
			{Rect: image.Rect(0, 100, 200, 200), Range: scan.ByteRange{Start: 9, End: 17}},
		}},
	}, nil
}

func (m *readModel) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closes++
	return m.closeErr
}

func (m *readModel) getReadCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.reads
}

// scene is the recognition over the shown vault Physics, which holds a scan of two pages, and the empty vault
// Chemistry.
type scene struct {
	space        *testsupport.Space
	chemistry    *testsupport.Space
	queue        *testsupport.Queue
	scans        *drawnScans
	model        *readModel
	modelErr     error
	recognitions *Recognition
	reportedMu   sync.Mutex
	reported     []string
}

func newScene(t *testing.T) *scene {
	t.Helper()
	s := &scene{
		space: testsupport.NewSpace("Physics"), chemistry: testsupport.NewSpace("Chemistry"), queue: testsupport.NewQueue(),
		scans: &drawnScans{pages: 2}, model: &readModel{},
	}
	s.space.Vault.SetFile(book, bookContent)
	s.connect(t, s.newHost())
	return s
}

func (s *scene) newHost() Host {
	spaces := testsupport.NewSpaces(s.space, s.chemistry)
	return Host{
		GetVault:  func(id domain.VaultID) Files { return spaces.Get(id).Vault },
		Store:     func(id domain.VaultID) Folder { return spaces.Get(id).Folder },
		GetTexts:  func(id domain.VaultID) host.TextVersions { return spaces.Get(id).Texts },
		Queue:     s.queue,
		Documents: s.scans,
		Records:   progressjson.Codec{},
		Report: func(what string, _ error) {
			s.reportedMu.Lock()
			defer s.reportedMu.Unlock()
			s.reported = append(s.reported, what)
		},
	}
}

func (s *scene) connect(t *testing.T, h Host) {
	t.Helper()
	recognitions, err := New(h, func(context.Context) (ports.Recognizer, error) {
		if s.modelErr != nil {
			return nil, s.modelErr
		}
		return s.model, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.recognitions = recognitions
}

func (s *scene) getReportedErrors() []string {
	s.reportedMu.Lock()
	defer s.reportedMu.Unlock()
	return slices.Clone(s.reported)
}

func (s *scene) run(ctx context.Context, req Request) (Result, error) {
	req, key, err := s.recognitions.claim(ctx, req)
	if err != nil {
		return Result{}, err
	}
	release := sync.OnceFunc(func() { s.recognitions.release(key) })
	defer release()
	return s.recognitions.runRecognition(ctx, req, release)
}

func (s *scene) recognize(t *testing.T) {
	t.Helper()
	if _, err := s.run(t.Context(), Request{Vault: "Physics", Path: book, IsUserStarted: true}); err != nil {
		t.Fatal(err)
	}
}

func (s *scene) blockModel() (started <-chan struct{}, release func()) {
	startedCh, released := make(chan struct{}), make(chan struct{})
	start := sync.OnceFunc(func() { close(startedCh) })
	s.model.onRecognize = func(ctx context.Context) error {
		start()
		select {
		case <-released:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return startedCh, sync.OnceFunc(func() { close(released) })
}

func setRecord(t *testing.T, folder *testsupport.Folder, rec *progress.Record) {
	t.Helper()
	raw, err := progressjson.Codec{}.EncodeRecord(rec)
	if err != nil {
		t.Fatal(err)
	}
	folder.SetFile(progress.GetRecordName(rec.Path), string(raw))
}

func newPartialRecord() *progress.Record {
	return &progress.Record{
		Path: book, InputHash: domain.HashContent([]byte(bookContent)), Recipe: bookRecipe, PageCount: 2,
		Pages: [][]progress.Part{{{Text: "kept from before\n\n"}}},
	}
}

func (s *scene) readRecord(t *testing.T) *progress.Record {
	t.Helper()
	rec, err := progressjson.Codec{}.ParseRecord([]byte(s.space.Folder.GetFile(getBookRecordName())))
	if err != nil {
		t.Fatalf("read the record of %s: %v", book, err)
	}
	return rec
}

func (s *scene) checkFolder(t *testing.T, want ...string) {
	t.Helper()
	if names := s.space.Folder.ListNames(); !slices.Equal(names, want) {
		t.Errorf("the folder holds %v, want %v", names, want)
	}
}

func (s *scene) checkNoTask(t *testing.T) {
	t.Helper()
	if tasks := s.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks %+v are still shown", tasks)
	}
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.After(workDeadline)
	for !condition() {
		select {
		case <-deadline:
			t.Fatalf("after %v still not: %s", workDeadline, what)
		case <-time.After(time.Millisecond):
		}
	}
}
