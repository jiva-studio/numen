package link

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
)

// CursorFile is the file of the plugin's store folder of a vault that keeps the cursor of the file
// change feed of the vault.
const CursorFile = "links.cursor.json"

// cursorStore keeps the cursor in the plugin's folder of the store of a vault.
type cursorStore struct {
	folder Folder
}

func (s cursorStore) Read(ctx context.Context, name string) ([]byte, error) {
	return s.folder.Files.Read(ctx, name)
}

func (s cursorStore) Write(ctx context.Context, name string, content []byte) error {
	return s.folder.Writer.Write(ctx, name, content)
}

type textFetcher interface {
	FetchText(ctx context.Context, link Link) error
}

// backgroundRunner runs the fetch of the missing texts in the background and reports what fails.
type backgroundRunner interface {
	start(ctx context.Context, run func(ctx context.Context))
	reportError(what string, err error)
	reportBackgroundError(ctx context.Context, work string, link Link, err error)
}

// MissingTexts fetches the texts the link notes of the vault the host shows have not got, following the
// file change feed of the vault. isRunning is true while a run goes on, isAgain asks it to run once more
// when it ends, and isReview to read every link note in that run. isConfigured is true once the settings
// were applied.
type MissingTexts struct {
	pluginID    string
	getVault    func(domain.VaultID) Vault
	getStore    func(domain.VaultID) Folder
	getTexts    func(domain.VaultID) Texts
	getSettings func() fetch.Settings
	texts       textFetcher
	work        backgroundRunner

	mu           sync.Mutex
	isRunning    bool
	isAgain      bool
	isReview     bool
	isConfigured bool
}

// NewMissingTexts returns the fetch of the missing texts of the host, through texts. settings are
// evaluated on every run.
func NewMissingTexts(h Host, work *Background, texts *TextFetch, settings func() fetch.Settings) *MissingTexts {
	return &MissingTexts{
		pluginID: h.PluginID, getVault: h.GetVault, getStore: h.Store, getTexts: h.GetTexts, getSettings: settings,
		texts: texts, work: work,
		mu: sync.Mutex{}, isRunning: false, isAgain: false, isReview: false, isConfigured: false,
	}
}

// Configure applies the settings through update and fetches the missing texts in the background: over
// every link note when the automatic download was turned on after the first settings, and from the
// cursor of the feed otherwise.
func (m *MissingTexts) Configure(ctx context.Context, update func()) {
	wasAutomatic := m.getSettings().IsTextDownloadAutomatic
	update()
	m.mu.Lock()
	wasConfigured := m.isConfigured
	m.isConfigured = true
	m.mu.Unlock()
	m.StartMissingTextFetch(ctx, wasConfigured && !wasAutomatic)
}

// StartMissingTextFetch runs FetchMissingTexts in the background; a call while it runs makes it run
// once more after. With isReview set, the run fetches the text of every link note that has none, as
// it does when the feed resets. A failure is reported.
func (m *MissingTexts) StartMissingTextFetch(ctx context.Context, isReview bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.isReview = m.isReview || isReview
	if m.isRunning {
		m.isAgain = true
		return
	}
	m.isRunning = true
	m.work.start(ctx, func(runCtx context.Context) {
		for isReview := m.takeReview(); ; isReview = m.takeReview() {
			if err := m.fetchRun(runCtx, isReview); err != nil && runCtx.Err() == nil {
				m.work.reportError("download the missing texts of the links", err)
			}
			if !m.takeAgain() {
				return
			}
		}
	})
}

func (m *MissingTexts) fetchRun(ctx context.Context, isReview bool) error {
	if isReview {
		return m.fetchMissingTexts(ctx, true)
	}
	return m.FetchMissingTexts(ctx)
}

func (m *MissingTexts) takeReview() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	isReview := m.isReview
	m.isReview = false
	return isReview
}

func (m *MissingTexts) takeAgain() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.isAgain {
		m.isRunning = false
		return false
	}
	m.isAgain = false
	return true
}

// FetchMissingTexts fetches, while the setting to download texts automatically is on, the text of each
// link note of the vault the host shows that was added or got another address since the cursor of its
// file change feed and has no text of its address yet, one note at a time. When the feed resets, every
// link note of the vault is read. A fetch that fails is reported and passed over.
func (m *MissingTexts) FetchMissingTexts(ctx context.Context) error {
	return m.fetchMissingTexts(ctx, false)
}

func (m *MissingTexts) fetchMissingTexts(ctx context.Context, isReview bool) error {
	if !m.getSettings().IsTextDownloadAutomatic {
		return nil
	}
	shown, err := m.getVault("").Files.GetVault(ctx)
	if errors.Is(err, host.ErrNoVault) {
		return nil
	}
	if err != nil {
		return err
	}
	vault := m.getVault(shown.ID)
	from := changes.Source{Feed: vault.Feed, Store: cursorStore{folder: m.getStore(shown.ID)}, CursorFile: CursorFile}
	if isReview {
		if err := changes.Forget(ctx, from); err != nil {
			return err
		}
	}
	events := []string{host.EventFileAdded, host.EventNoteFrontmatterChanged}
	return changes.Follow(ctx, from, events,
		func(ctx context.Context, batch []host.FileChange) error {
			// gomutants:disable-next-line INTEGER_INCREMENT reason="An extra empty path is skipped before any read."
			paths := make([]string, 0, len(batch))
			for _, change := range batch {
				paths = append(paths, change.Path)
			}
			return m.fetchMissingTextsAt(ctx, vault.Files, paths)
		},
		func(ctx context.Context) error {
			paths, err := vault.Files.ListPathsOfType(ctx, NoteType)
			if err != nil {
				return err
			}
			return m.fetchMissingTextsAt(ctx, vault.Files, paths)
		})
}

func (m *MissingTexts) fetchMissingTextsAt(ctx context.Context, files Files, paths []string) error {
	isSeen := make(map[string]bool, len(paths))
	for _, path := range paths {
		// gomutants:disable-next-line EXPRESSION_REMOVE reason="readLink rejects an empty path before any file read."
		if path == "" || isSeen[path] {
			continue
		}
		isSeen[path] = true
		if err := m.fetchMissingText(ctx, files, path); err != nil {
			return err
		}
	}
	return nil
}

func (m *MissingTexts) fetchMissingText(ctx context.Context, files Files, path string) error {
	found, err := readLink(ctx, files, path)
	if errors.Is(err, ErrNotALink) || errors.Is(err, host.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	hasText, err := m.hasText(ctx, found)
	if err != nil || hasText {
		return err
	}
	if err := m.texts.FetchText(ctx, found); err != nil && ctx.Err() == nil {
		m.work.reportBackgroundError(ctx, "fetch the text of", found, err)
	}
	return ctx.Err()
}

func (m *MissingTexts) hasText(ctx context.Context, found Link) (bool, error) {
	listing, err := m.getTexts(found.Vault).ListVersions(ctx, found.Path)
	if err != nil {
		return false, fmt.Errorf("list the text versions of %s: %w", found.Path, err)
	}
	want := domain.TextSourceProperty{Key: urlKey, Value: found.URL}
	for _, version := range listing.Versions {
		if version.PluginID == m.pluginID && version.SourceProperty == want {
			return true, nil
		}
	}
	return false, nil
}
