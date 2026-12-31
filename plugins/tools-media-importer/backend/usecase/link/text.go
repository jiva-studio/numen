package link

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

// TextFetch fetches the text published at the address of a link and keeps it as a text version of the
// link note.
type TextFetch struct {
	getStore    func(domain.VaultID) Folder
	getTexts    func(domain.VaultID) Texts
	getFetcher  func() ports.Fetcher
	getSettings func() fetch.Settings
	files       TextFiles
	claims      *claims
	work        *Background
}

// NewTextFetch returns the text fetch of the host. fetcher and settings are evaluated on every fetch, so a
// changed setting applies to the next one. files writes the files kept for a link.
func NewTextFetch(h Host, work *Background, fetcher func() ports.Fetcher, settings func() fetch.Settings, files TextFiles) *TextFetch {
	return &TextFetch{
		getStore: h.Store, getTexts: h.GetTexts, getFetcher: fetcher, getSettings: settings, files: files, claims: newClaims(), work: work,
	}
}

// FetchText fetches the text published at a link's address and stores it as a text version of the
// link. An address that publishes no text stores nothing.
func (t *TextFetch) FetchText(ctx context.Context, link Link) error {
	task, err := t.beginTextFetch(ctx, link)
	if err != nil {
		return err
	}
	return t.endTextFetch(ctx, link, task)
}

// StartTextFetch shows the task of the text of a link and fetches the text in the background. It
// returns ErrBeingFetched, and starts nothing, when another run fetches the text. A failure of the
// fetch is current as the error of the task.
func (t *TextFetch) StartTextFetch(ctx context.Context, link Link) error {
	task, err := t.beginTextFetch(ctx, link)
	if err != nil {
		return err
	}
	t.work.start(ctx, func(runCtx context.Context) {
		t.work.reportBackgroundError(runCtx, "fetch the text of", link, t.endTextFetch(runCtx, link, task))
	})
	return nil
}

func (t *TextFetch) beginTextFetch(ctx context.Context, link Link) (host.Task, error) {
	if !t.claims.claim(link) {
		return host.Task{}, ErrBeingFetched
	}
	task := host.Task{
		ID: getTaskID("text", link.Vault, link.Path), Title: fetchingText, Detail: link.Path,
		CompletedCount: 0, TotalCount: 0, Unit: host.UnitThings, FailureReason: "", IsUserStarted: true,
	}
	t.work.reportTask(ctx, task)
	return task, nil
}

func (t *TextFetch) endTextFetch(ctx context.Context, link Link, task host.Task) error {
	defer t.claims.release(link)
	err := t.fetchText(ctx, records{store: t.getStore(link.Vault), files: t.files}, link)
	t.work.endTask(ctx, task, err)
	return err
}

func (t *TextFetch) fetchText(ctx context.Context, saved records, link Link) error {
	fetcher, settings := t.getFetcher(), t.getSettings()
	fetched, err := fetcher.GetText(ctx, string(link.Address), fetch.PreferredCaptions{
		Languages: settings.Captions, IsAutomatic: settings.IsAutomatic,
	})
	if errors.Is(err, fetch.ErrNothingDownloaded) {
		return nil
	}
	if err != nil {
		return err
	}
	model := fetcher.GetDownloadModel(ctx, string(link.Address))
	rec, err := saved.readRecord(ctx, link.Key)
	if err != nil {
		return err
	}
	rec.Address, rec.Title, rec.Producer = string(link.Address), fetched.Title, fetched.Producer
	rec.Downloader = model.Tool + " " + model.Version
	rec.Kind = getKind(fetched)
	segments, err := getSegments(t.files, fetched)
	// gomutants:disable-next-line BRANCH_IF reason="getSegments cannot fail for integer cue timestamps"
	if err != nil {
		return err
	}
	if err := saved.writeRecord(ctx, link.Key, rec); err != nil {
		return err
	}
	return t.putVersion(ctx, link, rec.Kind, segments)
}

func (t *TextFetch) putVersion(ctx context.Context, link Link, kind domain.TextKind, segments []domain.TextSegment) error {
	_, err := t.getTexts(link.Vault).PutVersion(ctx, host.TextPut{
		Path: link.Path, Key: link.Key, SourceProperty: domain.TextSourceProperty{Key: urlKey, Value: link.URL},
		Kind: kind, Segments: segments,
	})
	return err
}

// TextInfo describes the text fetched for the address of a link.
type TextInfo struct {
	Title    string
	Producer string
}

// GetTextInfo returns the title and the producer of the text fetched for the address of a link. A
// link with no text fetched has an empty title and producer.
func (t *TextFetch) GetTextInfo(ctx context.Context, link Link) (TextInfo, error) {
	rec, err := records{store: t.getStore(link.Vault), files: t.files}.readRecord(ctx, link.Key)
	if err != nil {
		return TextInfo{}, err
	}
	return TextInfo{Title: rec.Title, Producer: rec.Producer}, nil
}

// ReadArticle is the text of the live version of a link, read in the link's vault, and nothing
// where it has none.
func (t *TextFetch) ReadArticle(ctx context.Context, link Link) (string, error) {
	texts := t.getTexts(link.Vault)
	listing, err := texts.ListVersions(ctx, link.Path)
	// gomutants:disable-next-line EXPRESSION_REMOVE,INVERT_LOGICAL reason="ListVersions returns an empty list on error. Every version ID contains a slash."
	if err != nil || listing.Live == "" {
		return "", err
	}
	for _, version := range listing.Versions {
		if version.GetID() != listing.Live {
			continue
		}
		whole, err := host.ReadWholeText(ctx, texts, version)
		if err != nil {
			return "", err
		}
		return whole.Text, nil
	}
	return "", nil
}
