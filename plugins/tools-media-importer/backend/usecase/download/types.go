package download

import (
	"context"
	"errors"
	"io"
	"net/url"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/ytdlp"
)

// ErrNoTool is an address no provider on this machine supports.
var ErrNoTool = errors.New("unsupported protocol scheme for download")

// producerCaptions names the text a video site publishes as captions.
const producerCaptions = "captions"

// Provider is one source of what is published at an address.
type Provider interface {
	CanHandle(address string) bool
	GetDownloadModel(ctx context.Context, address string) fetch.Model
	GetMetadata(ctx context.Context, address string) (fetch.Metadata, error)
	GetText(ctx context.Context, address string, want fetch.PreferredCaptions) (fetch.Text, error)
}

// Player fetches the bytes of the media to play at the addresses it handles.
type Player interface {
	CanHandle(address string) bool
	Download(ctx context.Context, address string, media fetch.Media, into io.Writer) (fetch.Copy, error)
}

// Runner finds and runs external programs on the machine.
type Runner interface {
	LookPath(file string) (string, error)
	Environ() []string
	Run(ctx context.Context, command, env []string, into io.Writer, arguments ...string) (stdout []byte, combined string, err error)
	ReportError(what string, err error)
}

// Output reads what yt-dlp prints: the information of a video and its captions.
type Output interface {
	ParseInfo(raw []byte) (ytdlp.Info, error)
	ParseCues(raw []byte) ([]ytdlp.Cue, error)
}

// Paths writes the paths of the machine.
type Paths interface {
	// Join returns the path of the file called name in dir.
	Join(dir, name string) string
}

// Clock gets the current time and starts timers.
type Clock interface {
	Now() time.Time
	StartTimer(d time.Duration) <-chan time.Time
}

// Web fetches the page published at an address.
type Web interface {
	Fetch(ctx context.Context, target string) (io.ReadCloser, error)
	// ReadArticle returns the title and the text of the article in a page published at address.
	ReadArticle(page io.Reader, address *url.URL) (Article, error)
}

// Article is the title and the text of a page.
type Article struct {
	Title string
	Text  string
}

// FileEntry is a file of a folder and the bytes it holds.
type FileEntry struct {
	Name string
	Size int64
}

// Files manages temporary files and directories for a download.
type Files interface {
	WriteTemp(pattern string, content []byte) (string, error)
	CopyFile(path string, into io.Writer) error
	Delete(path string) error
	ReadDir(dir string) ([]FileEntry, error)
	WithTempDir(pattern string, fn func(dir string) error) error
}
