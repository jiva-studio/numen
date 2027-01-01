// Package recognition reads the text of a scanned file with the recognizer and puts it to the host as
// a positioned text version. A launcher starts
// recognitions that run until they end or the launcher is closed.
package recognition

import (
	"context"
	"errors"
	"fmt"
	"image"
	"maps"
	"path"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/scan"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/ports"
)

// VersionKey is the key the plugin keeps the recognition of a file under: one recognition a file.
const VersionKey = "recognition"

// batch is the number of pages read between two writes of the progress record.
const batch = 8

const paramPath = "path"

// Document is one file open for its pages to be drawn.
type Document interface {
	GetPageCount() int
	// HasTextLayer reports whether any page carries text of its own.
	HasTextLayer() bool
	// RenderPage draws one page, counted from zero, at the resolution given.
	RenderPage(index, dpi int) (image.Image, error)
	Close() error
}

// Documents opens the bytes of the file at a path, by its extension.
type Documents interface {
	// Prepare starts in the background what opening a document needs, so a recognition prepares while it waits for its turn.
	// report receives the failure.
	Prepare(report func(err error))
	Open(filePath string, raw []byte) (Document, error)
}

// Files is what a recognition reads of a vault: its files and its name.
type Files interface {
	host.FileReader
	GetVault(ctx context.Context) (domain.Vault, error)
}

// Folder is the part of the plugin's folder in the store of a vault that a recognition keeps its progress in.
type Folder interface {
	host.StoreWriter
	Read(ctx context.Context, name string) ([]byte, error)
}

// RecordFormat is the progress record of a recognition and the selector of a segment of its text.
type RecordFormat interface {
	ParseRecord(raw []byte) (*progress.Record, error)
	EncodeRecord(rec *progress.Record) ([]byte, error)
	// EncodeSelector returns the selector of the rectangles of the page at index, counted from zero.
	EncodeSelector(index int, boxes [][4]float32) (domain.Selector, error)
}

// Host is what a recognition works through: the vaults the file is read from, the plugin's folder
// its progress is kept in, the text versions it is put to, the queue it runs in, the documents
// it reads pages of, and the format of its progress.
type Host struct {
	GetVault  func(domain.VaultID) Files
	Store     func(domain.VaultID) Folder
	GetTexts  func(domain.VaultID) host.TextVersions
	Queue     host.Queue
	Documents Documents
	Records   RecordFormat
	Report    func(what string, err error)
}

// ErrAlreadyRecognizing is returned for a file another run is recognizing.
var ErrAlreadyRecognizing = errors.New("the file is already being recognized")

var errNotOpened = errors.New("open the file")

// Recognition reads files with the recognizer it opens. One run at a time locks a file of a vault.
type Recognition struct {
	host Host
	open func(ctx context.Context) (ports.Recognizer, error)

	mu      sync.Mutex
	running map[string]bool
}

// New returns the recognition through the host, with the function that opens the recognizer when a
// page is first read. A run reads all its pages with the recognizer it opened and closes it at its end.
func New(h Host, open func(ctx context.Context) (ports.Recognizer, error)) (*Recognition, error) {
	if h.GetVault == nil || h.Store == nil || h.GetTexts == nil || h.Queue == nil || h.Documents == nil || h.Records == nil || open == nil {
		return nil, errors.New("a recognition needs the vault, the store, the texts, the queue, the documents, the record format and a recognizer")
	}
	return &Recognition{
		host: h, open: open,
		mu: sync.Mutex{}, running: map[string]bool{},
	}, nil
}

// Request is one file to recognize. Vault is the vault that contains it, and is
// empty for the vault the host currently shows. A background request ends without reading a file
// whose last recognition of the same bytes failed; a user-started one reads it again.
type Request struct {
	Vault         domain.VaultID
	Path          string
	IsUserStarted bool
	Mode          settings.RecognizeMode
}

func (req Request) shouldCheckLayer() bool {
	return !req.IsUserStarted && req.Mode == settings.ModeWhenNoTextLayer && scan.IsPDF(req.Path)
}

// Result distinguishes an empty recognition from a PDF skipped because it has text.
type Result struct {
	Pages     int
	IsEmpty   bool
	IsSkipped bool
}

// Start claims the file and recognizes it in the background under ctx, and returns false when
// another run has locked the file. An empty vault is the vault the host shows when Start is called,
// and the run reads and writes only that vault. The channel is closed when the run ends. The file stops
// counting as running before its task is reported as ended.
func (r *Recognition) Start(ctx context.Context, req Request) (<-chan struct{}, bool, error) {
	req, key, err := r.claim(ctx, req)
	if errors.Is(err, ErrAlreadyRecognizing) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if !req.shouldCheckLayer() {
		if err := r.host.Queue.ReportTask(ctx, newTask(req)); err != nil {
			r.release(key)
			return nil, false, err
		}
	}
	runEnd := make(chan struct{})
	go func() {
		defer close(runEnd)
		release := sync.OnceFunc(func() { r.release(key) })
		defer release()
		// runRecognition reports a failure as the error of the task.
		_, err := r.runRecognition(ctx, req, release)
		// gomutants:disable-next-line EXPRESSION_REMOVE,INVERT_LOGICAL reason="Stderr logging of background recognition failure does not affect recognition state."
		if err != nil && ctx.Err() == nil {
			r.reportError("recognize "+req.Path, err)
		}
	}()
	return runEnd, true, nil
}

func (r *Recognition) reportError(what string, err error) {
	if r.host.Report != nil && err != nil {
		r.host.Report(what, err)
	}
}

func (r *Recognition) claim(ctx context.Context, req Request) (Request, string, error) {
	vault, err := r.GetVaultID(ctx, req.Vault)
	if err != nil {
		return Request{}, "", err
	}
	req.Vault = vault
	key := getRunKey(req.Vault, req.Path)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running[key] {
		return Request{}, "", fmt.Errorf("%s: %w", req.Path, ErrAlreadyRecognizing)
	}
	r.running[key] = true
	return req, key, nil
}

// IsRunning reports whether a run has locked the file of the vault. An empty vault ID means the vault
// the host shows.
func (r *Recognition) IsRunning(ctx context.Context, vault domain.VaultID, filePath string) (bool, error) {
	vault, err := r.GetVaultID(ctx, vault)
	if err != nil {
		return false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[getRunKey(vault, filePath)], nil
}

// GetVaultID returns the vault, or the vault the host shows where it is empty.
func (r *Recognition) GetVaultID(ctx context.Context, vault domain.VaultID) (domain.VaultID, error) {
	if vault != "" {
		return vault, nil
	}
	shown, err := r.host.GetVault("").GetVault(ctx)
	if err != nil {
		return "", fmt.Errorf("get the shown vault: %w", err)
	}
	return shown.ID, nil
}

func getRunKey(vault domain.VaultID, filePath string) string {
	return string(vault) + "\x00" + filePath
}

// FindLiveDerivedVersion returns the live version of the file of the vault when its source chain
// contains the version the named plugin stores under VersionKey: that version itself, or a version
// made from it. A recognition writes VersionKey only once it is complete. The host keeps live only a
// version whose chain matches the file as it is now. An empty vault ID means the vault the host shows.
func (r *Recognition) FindLiveDerivedVersion(ctx context.Context, vault domain.VaultID, filePath, pluginID string) (domain.TextVersion, bool, error) {
	listing, err := r.host.GetTexts(vault).ListVersions(ctx, filePath)
	if err != nil {
		return domain.TextVersion{}, false, err
	}
	byID := make(map[domain.TextVersionID]domain.TextVersion, len(listing.Versions))
	for _, version := range listing.Versions {
		byID[version.GetID()] = version
	}
	live, isLive := byID[listing.Live]
	seenIDs := map[domain.TextVersionID]bool{}
	for version, isFound := live, isLive; isFound && !seenIDs[version.GetID()]; version, isFound = byID[version.Source] {
		if version.Key == VersionKey && version.PluginID == pluginID {
			return live, true, nil
		}
		seenIDs[version.GetID()] = true
	}
	return domain.TextVersion{}, false, nil
}

func (r *Recognition) release(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, key)
}

func newTask(req Request) host.Task {
	return host.Task{
		ID: GetTaskID(req.Vault, req.Path), Title: "task.recognize", Params: map[string]string{"file": path.Base(req.Path)}, Detail: req.Path,
		CompletedCount: 0, TotalCount: 0, Unit: host.UnitThings, FailureReason: "", IsUserStarted: req.IsUserStarted,
	}
}

func (r *Recognition) runRecognition(ctx context.Context, req Request, release func()) (Result, error) {
	on := reach{vault: r.host.GetVault(req.Vault), store: r.host.Store(req.Vault), texts: r.host.GetTexts(req.Vault), format: r.host.Records}
	task := newTask(req)
	res, err := r.recognize(ctx, on, req, &task)
	release()
	if res.IsSkipped && err == nil {
		return res, nil
	}
	bg := context.WithoutCancel(ctx)
	if (err != nil || res.IsEmpty) && isMissing(bg, on.vault, req.Path) {
		r.reportError("delete the progress of "+req.Path, on.store.Delete(bg, progress.GetRecordName(req.Path)))
		return r.finishTask(bg, task.ID, res, err)
	}
	if err != nil && ctx.Err() == nil {
		setFailure(&task, err)
		if reportErr := r.host.Queue.ReportTask(bg, task); reportErr != nil {
			return res, errors.Join(err, reportErr)
		}
		return res, err
	}
	if err == nil && res.IsEmpty {
		setFailureKey(&task, "error.nothingRead", map[string]string{paramPath: req.Path})
		return res, r.host.Queue.ReportTask(bg, task)
	}
	return r.finishTask(bg, task.ID, res, err)
}

func setFailure(task *host.Task, err error) {
	unavailable, isUnavailable := errors.AsType[*ports.ModelError](err)
	switch {
	case isUnavailable:
		setFailureKey(task, "error.modelUnavailable", map[string]string{"model": unavailable.Model})
	case errors.Is(err, errNotOpened):
		setFailureKey(task, "error.unreadableFile", map[string]string{paramPath: task.Detail})
	default:
		setFailureKey(task, "error.notRecognized", map[string]string{paramPath: task.Detail})
	}
}

func setFailureKey(task *host.Task, key string, params map[string]string) {
	maps.Copy(params, task.Params)
	task.FailureReason, task.Params = key, params
}

func (r *Recognition) finishTask(ctx context.Context, taskID string, res Result, err error) (Result, error) {
	if finishErr := r.host.Queue.FinishTask(ctx, taskID); err == nil {
		return res, finishErr
	}
	return res, err
}

func GetTaskID(vault domain.VaultID, filePath string) string {
	return "recognize:" + string(vault) + ":" + filePath
}

// StatFile returns the metadata of a file of a vault. An empty vault ID means the vault the host shows.
func (r *Recognition) StatFile(ctx context.Context, vault domain.VaultID, filePath string) (domain.FileStat, error) {
	return r.host.GetVault(vault).StatFile(ctx, filePath)
}

func isMissing(ctx context.Context, vault host.FileReader, filePath string) bool {
	_, err := vault.StatFile(ctx, filePath)
	return errors.Is(err, host.ErrNotExist)
}

// reach is the vault a recognition reads, its store and its text versions, all of one vault.
type reach struct {
	vault  host.FileReader
	store  Folder
	texts  host.TextVersions
	format RecordFormat
}

func (req Request) getWork(ctx context.Context, r *Recognition, task host.Task, rec *progress.Record) host.Work {
	notifyWaiting := func() {
		if req.shouldCheckLayer() {
			return
		}
		if rec != nil {
			task.CompletedCount, task.TotalCount = int64(len(rec.Pages)), int64(rec.PageCount)
		}
		// gomutants:disable-next-line CONDITIONALS_NEGATION,BRANCH_IF reason="Stderr logging of waiting task failure does not affect recognition state."
		if err := r.host.Queue.ReportTask(ctx, task); err != nil {
			r.reportError("show the task "+task.ID, err)
		}
	}
	return host.Work{IsUserStarted: req.IsUserStarted, NotifyWaiting: notifyWaiting}
}

func (r *Recognition) recognize(ctx context.Context, on reach, req Request, task *host.Task) (res Result, err error) {
	raw, _, err := on.vault.Read(ctx, req.Path)
	if err != nil {
		return Result{}, fmt.Errorf("read %s: %w", req.Path, err)
	}
	inputHash := domain.HashContent(raw)
	rec, err := readRecord(ctx, on.store, on.format, req.Path)
	if err != nil {
		return Result{}, err
	}
	if rec.HasFailed(inputHash) {
		if !req.IsUserStarted {
			return Result{}, nil
		}
		rec.Failure = ""
	}
	r.host.Documents.Prepare(func(err error) { r.reportError("prepare the documents", err) })
	turn, err := host.InferenceQueue(r.host.Queue.EnqueueWork).Acquire(ctx, req.getWork(ctx, r, *task, rec))
	if err != nil {
		return Result{}, fmt.Errorf("wait for a turn to recognize %s: %w", req.Path, err)
	}
	defer func() { err = errors.Join(err, turn.Release()) }()
	doc, err := r.host.Documents.Open(req.Path, raw)
	if err != nil {
		return Result{}, keepFailure(ctx, on.store, on.format, getFailedRecord(rec, req.Path, inputHash), fmt.Errorf("%w: %w", errNotOpened, err))
	}
	// gomutants:disable-next-line STATEMENT_REMOVE reason="Document implementations opened by Reader return nil on Close."
	defer func() { err = errors.Join(err, doc.Close()) }()
	if req.shouldCheckLayer() && doc.HasTextLayer() {
		return Result{Pages: 0, IsEmpty: false, IsSkipped: true}, nil
	}
	recognizer, err := r.open(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("open the recognizer: %w", err)
	}
	defer func() { err = errors.Join(err, recognizer.Close()) }()
	model := recognizer.GetRecognitionModel()
	rec = keepOrRestart(rec, req.Path, inputHash, model, doc.GetPageCount())

	if err := r.readPages(ctx, pageReader{doc: doc, recognizer: recognizer, dpi: model.DPI, store: on.store, task: task}, rec); err != nil {
		return Result{}, keepFailure(ctx, on.store, on.format, rec, err)
	}
	return putVersion(ctx, on, rec, int64(len(raw)))
}

func keepOrRestart(rec *progress.Record, path, inputHash string, model scan.Model, pageCount int) *progress.Record {
	recipe := fmt.Sprintf("%s|%s|%s|%d", model.From, model.Layout, model.Recognizer, model.DPI)
	if rec.IsFor(inputHash, recipe) {
		return rec
	}
	return &progress.Record{Path: path, InputHash: inputHash, Recipe: recipe, PageCount: pageCount, Pages: nil, Failure: ""}
}

func getFailedRecord(rec *progress.Record, path, inputHash string) *progress.Record {
	if rec != nil && rec.InputHash == inputHash {
		return rec
	}
	return &progress.Record{Path: path, InputHash: inputHash, Recipe: "", PageCount: 0, Pages: nil, Failure: ""}
}

func keepFailure(ctx context.Context, store Folder, format RecordFormat, rec *progress.Record, err error) error {
	if ctx.Err() != nil {
		return err
	}
	rec.Failure = err.Error()
	return errors.Join(err, writeRecord(ctx, store, format, rec))
}

func getEmptyReason(path string) string {
	return fmt.Sprintf("%s says nothing that could be read, and nothing was kept", path)
}

// pageReader is what the pages of one file are read with.
type pageReader struct {
	doc        Document
	recognizer ports.Recognizer
	dpi        int
	store      Folder
	task       *host.Task
}

func (r *Recognition) readPages(ctx context.Context, on pageReader, rec *progress.Record) error {
	on.task.TotalCount, on.task.CompletedCount = int64(rec.PageCount), int64(len(rec.Pages))
	if err := r.host.Queue.ReportTask(ctx, *on.task); err != nil {
		return err
	}
	for index := len(rec.Pages); index < rec.PageCount; index++ {
		page, err := on.doc.RenderPage(index, on.dpi)
		if err != nil {
			return err
		}
		blocks, err := on.recognizer.Recognize(ctx, page)
		if err != nil {
			return fmt.Errorf("recognize page %d of %s: %w", index+1, rec.Path, err)
		}
		rec.Pages = append(rec.Pages, newPage(page.Bounds(), blocks))
		if (index+1)%batch == 0 {
			if err := writeRecord(ctx, on.store, r.host.Records, rec); err != nil {
				return err
			}
		}
		on.task.CompletedCount = int64(index + 1)
		if err := r.host.Queue.ReportTask(ctx, *on.task); err != nil {
			return err
		}
	}
	return nil
}

func putVersion(ctx context.Context, on reach, rec *progress.Record, inputSize int64) (Result, error) {
	store := on.store
	text, err := getText(on.format, rec)
	if err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(text.Text) == "" {
		empty := &progress.Record{
			Path: rec.Path, InputHash: rec.InputHash, Recipe: rec.Recipe, PageCount: rec.PageCount, Pages: nil,
			Failure: getEmptyReason(rec.Path),
		}
		if err := writeRecord(ctx, store, on.format, empty); err != nil {
			return Result{}, err
		}
		return Result{Pages: rec.PageCount, IsEmpty: true, IsSkipped: false}, nil
	}
	_, err = on.texts.PutVersion(ctx, host.TextPut{
		Path: rec.Path, Key: VersionKey, Source: "", Kind: progress.TextKind, InputHash: rec.InputHash, InputSize: inputSize,
		KeptSegmentCount: 0, Segments: text.GetSegments(), IsPartial: false,
	})
	if err != nil {
		return Result{}, fmt.Errorf("report the recognition of %s: %w", rec.Path, err)
	}
	if err := store.Delete(ctx, progress.GetRecordName(rec.Path)); err != nil {
		return Result{}, err
	}
	return Result{Pages: rec.PageCount, IsEmpty: false, IsSkipped: false}, nil
}
