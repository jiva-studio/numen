package link

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
)

// ImportRequest is one address to import. An empty Vault is the vault the host shows.
type ImportRequest struct {
	Vault               domain.VaultID
	Folder              string
	URL                 string
	ShouldDownloadVideo bool
}

// ImportResult is the link note of an address and what was fetched for it. Error is the reason the
// text was not fetched, and DownloadError the reason no download was started.
type ImportResult struct {
	Path           string
	Title          string
	Producer       string
	Bytes          int
	HasText        bool
	Error          string
	DownloadTaskID string
	DownloadError  string
}

// noteFinder finds the link note of an address, or creates it.
type noteFinder interface {
	FindOrCreate(ctx context.Context, vault domain.VaultID, folder, raw string) (Link, bool, error)
	findOrCreateTitled(ctx context.Context, folder, raw string) (Link, bool, error)
}

// textReader fetches the text of a link and reads what was fetched.
type textReader interface {
	FetchText(ctx context.Context, link Link) error
	ReadArticle(ctx context.Context, link Link) (string, error)
	GetTextInfo(ctx context.Context, link Link) (TextInfo, error)
}

type mediaCopier interface {
	IsCopyable(parsed address.URL) bool
	Copy(ctx context.Context, link Link, media fetch.Media) (int64, error)
	StartCopy(ctx context.Context, link Link, media fetch.Media)
}

// Importer makes the link notes of addresses and fetches what they publish.
type Importer struct {
	notes  noteFinder
	texts  textReader
	copies mediaCopier
	work   *Background
}

// NewImporter returns the import of addresses through notes, texts and copies.
func NewImporter(work *Background, notes *Notes, texts *TextFetch, copies *MediaCopy) *Importer {
	return &Importer{notes: notes, texts: texts, copies: copies, work: work}
}

// ImportURL creates the link note of the address, or finds it, fetches its text before it returns,
// and starts the download of the video when requested. A failed fetch is reported in the result and
// the note is kept.
func (i *Importer) ImportURL(ctx context.Context, req ImportRequest) (ImportResult, error) {
	made, _, err := i.notes.FindOrCreate(ctx, req.Vault, req.Folder, req.URL)
	if err != nil {
		return ImportResult{}, err
	}
	out := ImportResult{
		Path: made.Path, Title: "", Producer: "", Bytes: 0, HasText: false, Error: "", DownloadTaskID: "", DownloadError: "",
	}
	if err := i.fetchImportedText(ctx, made, &out); err != nil {
		out.Error = err.Error()
	}
	if req.ShouldDownloadVideo {
		i.startImportedCopy(ctx, made, &out)
	}
	return out, nil
}

// CreateLinks creates the link notes of the addresses in folder and starts the fetch of each new one.
// It returns the paths of the notes, once each, and the addresses that failed; an address that is not
// a web address is left out of both.
func (i *Importer) CreateLinks(ctx context.Context, folder string, urls []string) (paths, failed []string) {
	paths, failed = []string{}, []string{}
	for _, raw := range urls {
		made, isFound, err := i.notes.findOrCreateTitled(ctx, folder, raw)
		if errors.Is(err, address.ErrNotAURL) {
			continue
		}
		if err != nil {
			failed = append(failed, raw)
			continue
		}
		if !isFound {
			i.StartFetch(ctx, made)
		}
		if !slices.Contains(paths, made.Path) {
			paths = append(paths, made.Path)
		}
	}
	return paths, failed
}

// StartFetch fetches the text of a link in the background, and a copy of the video where one is
// published. A failure is current as the task of the work that failed.
func (i *Importer) StartFetch(ctx context.Context, link Link) {
	i.work.start(ctx, func(runCtx context.Context) {
		i.work.reportBackgroundError(runCtx, "fetch the text of", link, i.texts.FetchText(runCtx, link))
		if i.copies.IsCopyable(link.Address) {
			_, err := i.copies.Copy(runCtx, link, fetch.MediaVideo)
			i.work.reportBackgroundError(runCtx, "copy the video of", link, err)
		}
	})
}

func (i *Importer) fetchImportedText(ctx context.Context, made Link, out *ImportResult) error {
	fetchErr := i.texts.FetchText(ctx, made)
	return errors.Join(fetchErr, i.readImportedText(ctx, made, out))
}

func (i *Importer) readImportedText(ctx context.Context, made Link, out *ImportResult) error {
	text, err := i.texts.ReadArticle(ctx, made)
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="ReadArticle returns empty text with every error."
	if err != nil || text == "" {
		return err
	}
	info, err := i.texts.GetTextInfo(ctx, made)
	if err != nil {
		return err
	}
	out.Title, out.Producer, out.HasText, out.Bytes = info.Title, info.Producer, true, len(text)
	return nil
}

func (i *Importer) startImportedCopy(ctx context.Context, made Link, out *ImportResult) {
	if !i.copies.IsCopyable(made.Address) {
		out.DownloadError = ErrNotCopyable.Error()
		return
	}
	i.copies.StartCopy(ctx, made, fetch.MediaVideo)
	out.DownloadTaskID = GetCopyTaskID(made.Vault, made.Path)
}
