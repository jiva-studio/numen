package link

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

// copyChunk is how much of a copy is sent to the store in one call.
const copyChunk = 1 << 20

// MediaCopy copies the media an address publishes, the video or the sound alone, into the plugin's
// folder, shares one copy among the link notes of the address and deletes a copy no note refers to.
type MediaCopy struct {
	pluginID    string
	getVault    func(domain.VaultID) Vault
	getStore    func(domain.VaultID) Folder
	getFetcher  func() ports.Fetcher
	getSettings func() fetch.Settings
	claims      *claims
	work        *Background
}

// NewMediaCopy returns the media copy of the host. fetcher and settings are evaluated on every copy, so
// a changed setting applies to the next one.
func NewMediaCopy(h Host, work *Background, fetcher func() ports.Fetcher, settings func() fetch.Settings) *MediaCopy {
	return &MediaCopy{
		pluginID: h.PluginID, getVault: h.GetVault, getStore: h.Store, getFetcher: fetcher, getSettings: settings,
		claims: newClaims(), work: work,
	}
}

// IsCopyable reports whether something on this machine copies what the address publishes.
func (m *MediaCopy) IsCopyable(parsed address.URL) bool {
	return m.getFetcher().CanCopy(string(parsed))
}

// Copy copies the media a link's address publishes, the video or the sound alone, into the plugin's
// folder, through the core's queue, writes its address into the note under media, and returns its
// size. A copy of the same media already stored is shared and not downloaded again; a copy no link
// note refers to any more is deleted.
func (m *MediaCopy) Copy(ctx context.Context, link Link, media fetch.Media) (int64, error) {
	task, size, err := m.beginCopy(ctx, link, media)
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="An error from beginCopy always gives a nil task."
	if err != nil || task == nil {
		return size, err
	}
	return m.endCopy(ctx, link, media, *task)
}

// StartCopy copies the media of a link in the background. A failure is current as its task.
func (m *MediaCopy) StartCopy(ctx context.Context, link Link, media fetch.Media) {
	m.work.start(ctx, func(runCtx context.Context) {
		_, err := m.Copy(runCtx, link, media)
		m.work.reportBackgroundError(runCtx, "copy the video of", link, err)
	})
}

// StartMediaCopy shows the task of the copy of the media of a link and copies them in the
// background. Where the requested media are already stored it starts nothing and returns their size
// and false. It returns ErrBeingFetched where another run copies the media, and ErrNotCopyable where
// nothing copies what the address publishes. A failure of the copy is current as the error of the task.
func (m *MediaCopy) StartMediaCopy(ctx context.Context, link Link, media fetch.Media) (int64, bool, error) {
	task, size, err := m.beginCopy(ctx, link, media)
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="An error from beginCopy always gives a nil task."
	if err != nil || task == nil {
		return size, false, err
	}
	m.work.start(ctx, func(runCtx context.Context) {
		_, err := m.endCopy(runCtx, link, media, *task)
		m.work.reportBackgroundError(runCtx, "copy the video of", link, err)
	})
	return 0, true, nil
}

func (m *MediaCopy) beginCopy(ctx context.Context, link Link, media fetch.Media) (*host.Task, int64, error) {
	if !m.claims.claim(link) {
		return nil, 0, ErrBeingFetched
	}
	task, size, err := m.prepareCopy(ctx, link, media)
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="An error from prepareCopy always gives a nil task."
	if err != nil || task == nil {
		m.claims.release(link)
	}
	return task, size, err
}

func (m *MediaCopy) prepareCopy(ctx context.Context, link Link, media fetch.Media) (*host.Task, int64, error) {
	kept, isKept, err := folder{store: m.getStore(link.Vault)}.findCopy(ctx, link.Key, media)
	if err != nil {
		return nil, 0, err
	}
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="A missing copy has zero size and fails the size check."
	if isKept && kept.Size > 0 {
		// The copy is kept by the address: the link notes of the address share it, and a note made
		// again after the first was deleted points at it.
		return nil, kept.Size, m.publishCopy(ctx, link, kept.Name)
	}
	if !m.getFetcher().CanCopy(string(link.Address)) {
		return nil, 0, ErrNotCopyable
	}
	task := host.Task{
		ID: GetCopyTaskID(link.Vault, link.Path), Title: copyingVideo, Detail: link.Path,
		CompletedCount: 0, TotalCount: 0, Unit: host.UnitBytes, FailureReason: "", IsUserStarted: true,
	}
	m.work.reportTask(ctx, task)
	return &task, 0, nil
}

func (m *MediaCopy) endCopy(ctx context.Context, link Link, media fetch.Media, task host.Task) (int64, error) {
	defer m.claims.release(link)
	size, err := m.copy(ctx, m.getFetcher(), m.getSettings(), link, media, task)
	m.work.endTask(ctx, task, err)
	return size, err
}

func (m *MediaCopy) copy(ctx context.Context, fetcher ports.Fetcher, settings fetch.Settings, link Link, media fetch.Media, task host.Task) (size int64, err error) {
	meta, err := fetcher.GetMetadata(ctx, string(link.Address))
	if err != nil {
		return 0, err
	}
	if settings.CopyMaxSize > 0 && meta.Bytes > settings.CopyMaxSize {
		return meta.Bytes, &fetch.SizeError{Bytes: meta.Bytes}
	}
	turn, err := m.work.takeTurn(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, turn.Release()) }()

	part := link.Key + partExt
	store := m.getStore(link.Vault)
	if err := store.Writer.Delete(ctx, part); err != nil {
		return 0, err
	}
	into := &storeWriter{
		limit: settings.CopyMaxSize,
		appendChunk: func(chunk []byte) error {
			return store.Writer.Append(ctx, part, chunk)
		},
		report: func(byteCount int64) {
			task.CompletedCount, task.TotalCount = byteCount, meta.Bytes
			m.work.reportTask(ctx, task)
		},
		pending:   nil,
		byteCount: 0,
	}
	copied, err := fetcher.Download(ctx, string(link.Address), media, into)
	if err == nil {
		err = into.flush()
	}
	if err != nil {
		return 0, errors.Join(err, store.Writer.Delete(context.WithoutCancel(ctx), part))
	}
	ext := strings.ToLower(copied.Extension)
	if !isCopyExt(ext) {
		return 0, errors.Join(&extensionError{extension: ext}, store.Writer.Delete(ctx, part))
	}
	name := getCopyName(link.Key, media, ext)
	if err := store.Writer.Rename(ctx, part, name); err != nil {
		return 0, err
	}
	return into.byteCount, m.publishCopy(ctx, link, name)
}

func (m *MediaCopy) publishCopy(ctx context.Context, link Link, name string) error {
	if err := setAddress(ctx, m.getVault(link.Vault), link, mediaKey, getAddress(m.pluginID, name)); err != nil {
		return err
	}
	return m.deleteUnreferencedCopies(ctx, link)
}

// DeleteCopy takes the address of the copy out of the note, and deletes the copy where no other
// link note refers to it. It waits for a running copy of the same address to end.
func (m *MediaCopy) DeleteCopy(ctx context.Context, link Link) error {
	if err := m.claims.waitClaim(ctx, link); err != nil {
		return err
	}
	defer m.claims.release(link)
	if err := setAddress(ctx, m.getVault(link.Vault), link, mediaKey, ""); err != nil {
		return err
	}
	return m.deleteUnreferencedCopies(ctx, link)
}

func (m *MediaCopy) deleteUnreferencedCopies(ctx context.Context, link Link) error {
	store := m.getStore(link.Vault)
	names, err := folder{store: store}.listCopies(ctx, link.Key)
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="A failed listCopies returns no names."
	if err != nil || len(names) == 0 {
		return err
	}
	referred, err := listMediaAddresses(ctx, m.getVault(link.Vault).Files, link)
	if err != nil {
		return err
	}
	var errs []error
	for _, name := range names {
		if !referred[getAddress(m.pluginID, name)] {
			errs = append(errs, store.Writer.Delete(ctx, name))
		}
	}
	return errors.Join(errs...)
}

func listMediaAddresses(ctx context.Context, files Files, link Link) (map[string]bool, error) {
	paths, err := files.ListPathsOfType(ctx, NoteType)
	if err != nil {
		return nil, err
	}
	referred := map[string]bool{}
	for _, path := range append(paths, link.Path) {
		raw, _, err := files.Read(ctx, path)
		if errors.Is(err, host.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="markdown.Parse ignores FileStat.Size"
		note := markdown.Parse(domain.FileStat{Path: path, Kind: "", Size: 0, ModTime: time.Time{}}, raw)
		if note.Type == NoteType {
			referred[getText(note.Frontmatter[mediaKey])] = true
		}
	}
	return referred, nil
}

// storeWriter appends what is written to a file of the store, a chunk at a time, and stops past a
// limit of bytes.
type storeWriter struct {
	limit       int64
	appendChunk func(chunk []byte) error
	report      func(byteCount int64)
	pending     []byte
	byteCount   int64
}

func (w *storeWriter) Write(p []byte) (int, error) {
	if w.limit > 0 && w.byteCount+int64(len(w.pending))+int64(len(p)) > w.limit {
		return 0, ErrTooLarge
	}
	w.pending = append(w.pending, p...)
	for len(w.pending) >= copyChunk {
		if err := w.send(w.pending[:copyChunk]); err != nil {
			return 0, err
		}
		w.pending = w.pending[copyChunk:]
	}
	return len(p), nil
}

func (w *storeWriter) flush() error {
	if len(w.pending) == 0 {
		return nil
	}
	err := w.send(w.pending)
	w.pending = nil
	return err
}

func (w *storeWriter) send(chunk []byte) error {
	if err := w.appendChunk(chunk); err != nil {
		return err
	}
	w.byteCount += int64(len(chunk))
	w.report(w.byteCount)
	return nil
}
