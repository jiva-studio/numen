// Package link keeps what is published at the addresses the vault's links hold. A link is a note of
// type `link` whose frontmatter holds one address under `url`. The text published there, the prose
// of an article or the captions of a video, is stored in the plugin's folder of the vault's store
// and put to the host as a text version of the note. One copy of the media of an address, the video
// or the sound alone, is downloaded into the same folder and shared by the link notes of the
// address, and the page that frames its player is written there; the note names both by their
// plugin:// addresses under `media` and `page`.
package link

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	pathpkg "path"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/linkrecord"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/selector"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

// NoteType is the `type` a link note carries in its frontmatter.
const NoteType domain.NoteType = "link"

// The frontmatter keys a link note is written with.
const (
	typeKey  = "type"
	urlKey   = "url"
	mediaKey = "media"
	pageKey  = "page"
)

var (
	// ErrNotALink is a file that is not a link note holding a web address.
	ErrNotALink = errors.New("this file is no link note holding a web address")

	// ErrBeingFetched is a link another run is fetching for. Nothing was done.
	ErrBeingFetched = errors.New("what this link points at is already being fetched")

	// ErrNotCopyable is an address nothing on this machine copies.
	ErrNotCopyable = errors.New("nothing on this machine copies what this address publishes")

	// ErrTooLarge is a copy larger than the settings let one be.
	ErrTooLarge = fetch.ErrTooLarge
)

// Clock gets the current time.
type Clock interface {
	Now() time.Time
}

// Files is what the links read of a vault: its link notes, its name and its index.
type Files interface {
	Read(ctx context.Context, path string) ([]byte, domain.FileStat, error)
	GetVault(ctx context.Context) (domain.Vault, error)
	ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error)
	Scan(ctx context.Context, paths []string) error
}

// Vault is the calls the links make on one vault, each through the narrow interface it needs.
type Vault struct {
	Files  Files
	Writer host.FileWriter
	Feed   host.FileChangeLister
}

// Folder is the plugin's folder in the store of a vault, through the narrow interface of each of its calls.
type Folder struct {
	Files  host.StoreReader
	Writer host.StoreWriter
}

// TextFiles writes the content of the files kept for a link: the record beside its text, and the
// selectors of the segments of its text.
type TextFiles interface {
	EncodeRecord(rec linkrecord.Record) ([]byte, error)
	DecodeRecord(raw []byte) (linkrecord.Record, error)
	EncodeTime(at selector.Time) (domain.Selector, error)
}

// Texts is the text versions of a vault: recorded, listed and read.
type Texts interface {
	host.TextVersions
	host.TextReader
}

// Host is what the plugin works through the host. Entropy fills the identifiers of the link notes it
// creates.
type Host struct {
	PluginID string
	GetVault func(domain.VaultID) Vault
	Store    func(domain.VaultID) Folder
	GetTexts func(domain.VaultID) Texts
	Queue    host.Queue
	Entropy  ports.Entropy
	Clock    Clock
	Report   func(what string, err error)
}

// Link is one link note. Key names the text stored for its address, and URL is the url property as
// the note writes it, the root of its text version. Vault is the identity of the vault the note is
// in, read from the host when the note is read or made, so the work on a link of the current vault is
// keyed as that vault's and not as no vault.
type Link struct {
	Vault   domain.VaultID
	Path    string
	Address address.URL
	Key     string
	URL     string
}

func readLink(ctx context.Context, vault Files, path string) (Link, error) {
	if !strings.EqualFold(pathpkg.Ext(path), domain.NoteExtension) {
		return Link{}, fmt.Errorf("%s: %w", path, ErrNotALink)
	}
	raw, _, err := vault.Read(ctx, path)
	if err != nil {
		return Link{}, err
	}
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="markdown.Parse ignores FileStat.Size"
	note := markdown.Parse(domain.FileStat{Path: path, Kind: "", Size: 0, ModTime: time.Time{}}, raw)
	value, isText := note.Frontmatter[urlKey].(string)
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="A failed string assertion sets value to the empty string."
	if note.Type != NoteType || !isText || value == "" {
		return Link{}, fmt.Errorf("%s: %w", path, ErrNotALink)
	}
	parsed, err := address.Parse(value)
	if err != nil {
		return Link{}, fmt.Errorf("%s: %w: %w", path, ErrNotALink, err)
	}
	return newLinkIn(ctx, vault, path, parsed, raw)
}

func newLink(path string, parsed address.URL, raw []byte) Link {
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="markdown.Parse ignores FileStat.Size"
	note := markdown.Parse(domain.FileStat{Path: path, Kind: "", Size: 0, ModTime: time.Time{}}, raw)
	return Link{
		Vault: "", Path: path, Address: parsed, Key: getKey(parsed), URL: getText(note.Frontmatter[urlKey]),
	}
}

func getText(value any) string {
	text, isText := value.(string)
	// gomutants:disable-next-line BRANCH_IF reason="A failed string assertion yields an empty string."
	if !isText {
		return ""
	}
	return text
}

func getKey(parsed address.URL) string { return domain.HashContent([]byte(parsed)) }

func getAddress(pluginID, name string) string {
	// The core resolves plugin://<plugin id>/<path> to the file at path in that plugin's store.
	return (&url.URL{Scheme: "plugin", Host: pluginID, Path: "/" + name}).String()
}

func setAddress(ctx context.Context, vault Vault, link Link, key, value string) error {
	raw, stat, err := vault.Files.Read(ctx, link.Path)
	if err != nil {
		return err
	}
	doc, err := markdown.Open(raw)
	if err != nil {
		return err
	}
	if err := doc.Frontmatter().SetScalar(key, value); err != nil {
		return err
	}
	content := doc.Bytes()
	if bytes.Equal(content, raw) {
		return nil
	}
	_, err = vault.Writer.Write(ctx, link.Path, content, stat)
	return err
}

func newLinkIn(ctx context.Context, vault Files, path string, parsed address.URL, raw []byte) (Link, error) {
	v, err := vault.GetVault(ctx)
	if err != nil {
		return Link{}, err
	}
	made := newLink(path, parsed, raw)
	made.Vault = v.ID
	return made, nil
}

func newEntropyReader(entropy ports.Entropy) io.Reader {
	if entropy == nil {
		// The ULID generator refuses a nil reader with ulid.ErrNoEntropy.
		return nil
	}
	return entropyReader{fill: entropy.Fill}
}

type entropyReader struct{ fill func(b []byte) }

func (r entropyReader) Read(b []byte) (int, error) {
	r.fill(b)
	return len(b), nil
}
