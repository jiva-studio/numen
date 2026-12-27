package link

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/linkjson"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/playerpage"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/random"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

const testPluginID = "md.numen.tools.media.importer"

// TestLinks is the use cases of the package over one host, built as the service builds them.
type TestLinks struct {
	*Background
	*Notes
	*TextFetch
	*MediaCopy
	*MissingTexts
	*Importer
}

func NewTestLinks(h Host, fetcher func() ports.Fetcher, settings func() fetch.Settings) *TestLinks {
	work := NewBackground(h)
	notes := NewNotes(h, work, fetcher, playerpage.Renderer{})
	texts := NewTextFetch(h, work, fetcher, settings, linkjson.Codec{})
	copies := NewMediaCopy(h, work, fetcher, settings)
	return &TestLinks{
		Background: work, Notes: notes, TextFetch: texts, MediaCopy: copies,
		MissingTexts: NewMissingTexts(h, work, texts, settings), Importer: NewImporter(work, notes, texts, copies),
	}
}

// NewTestHost returns the host of the plugin over the stubs.
func NewTestHost(spaces *testsupport.Spaces, queue host.Queue) Host {
	source := new(clocktest.Fake)
	source.Set(time.Unix(1_700_000_000, 0))
	return Host{
		PluginID: testPluginID,
		GetVault: func(id domain.VaultID) Vault {
			space := spaces.Get(id)
			return Vault{Files: space.Vault, Writer: space.Vault, Feed: space.Feed}
		},
		Store: func(id domain.VaultID) Folder {
			space := spaces.Get(id)
			return Folder{Files: space.Folder, Writer: space.Folder}
		},
		GetTexts: func(id domain.VaultID) Texts { return spaces.Get(id).Texts },
		Queue:    queue,
		Clock:    source,
		Entropy:  random.Entropy{},
	}
}

// stubbedLinks is the links over the vault Mills, with the settings and the answers of the fetcher a test sets.
type stubbedLinks struct {
	*TestLinks
	space    *testsupport.Space
	queue    *testsupport.Queue
	fetcher  *stubFetcher
	mu       sync.Mutex
	settings fetch.Settings
	failures []string
}

func newStubbedLinks(t *testing.T) *stubbedLinks {
	t.Helper()
	s := &stubbedLinks{
		space: testsupport.NewSpace("Mills", testPluginID),
		queue: testsupport.NewQueue(),
		fetcher: &stubFetcher{
			canCopy:   true,
			meta:      fetch.Metadata{Bytes: 4},
			text:      fetch.Text{Producer: "article", Title: "T", Prose: "body"},
			copyRes:   fetch.Copy{MediaType: "video/mp4", Extension: ".mp4"},
			copyBytes: []byte("data"),
		},
	}
	hosted := NewTestHost(testsupport.NewSpaces(s.space), s.queue)
	hosted.Report = func(what string, _ error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.failures = append(s.failures, what)
	}
	s.TestLinks = NewTestLinks(hosted, func() ports.Fetcher { return s.fetcher }, func() fetch.Settings {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.settings
	})
	t.Cleanup(s.Close)
	return s
}

func (s *stubbedLinks) setSettings(settings fetch.Settings) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = settings
}

// takeFailures returns the background failures reported since the last call.
func (s *stubbedLinks) takeFailures() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	failures := s.failures
	s.failures = nil
	return failures
}

func (s *stubbedLinks) create(t *testing.T, address string) Link {
	t.Helper()
	made, err := s.Create(t.Context(), "", "links", address)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func (s *stubbedLinks) writeFile(t *testing.T, name, content string) {
	t.Helper()
	if err := s.space.Folder.Write(t.Context(), name, []byte(content)); err != nil {
		t.Fatal(err)
	}
}

func (s *stubbedLinks) listFiles(t *testing.T) []string {
	t.Helper()
	files, err := s.space.Folder.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(files))
	for _, one := range files {
		names = append(names, one.Name)
	}
	return names
}

type stubFetcher struct {
	canCopy   bool
	meta      fetch.Metadata
	metaErr   error
	text      fetch.Text
	textErr   error
	copyRes   fetch.Copy
	copyBytes []byte
	copyErr   error
	downloads atomic.Int32
	onText    func(ctx context.Context) (fetch.Text, error)
}

func (f *stubFetcher) CanCopy(string) bool { return f.canCopy }

func (f *stubFetcher) GetDownloadModel(context.Context, string) fetch.Model {
	return fetch.Model{Tool: "tool", Version: "v2", Producer: "captions"}
}

func (f *stubFetcher) GetMetadata(context.Context, string) (fetch.Metadata, error) {
	return f.meta, f.metaErr
}

func (f *stubFetcher) GetText(ctx context.Context, _ string, _ fetch.PreferredCaptions) (fetch.Text, error) {
	if f.onText != nil {
		return f.onText(ctx)
	}
	return f.text, f.textErr
}

func (f *stubFetcher) Download(_ context.Context, _ string, _ fetch.Media, into io.Writer) (fetch.Copy, error) {
	f.downloads.Add(1)
	if len(f.copyBytes) > 0 {
		if _, err := into.Write(f.copyBytes); err != nil {
			return fetch.Copy{}, err
		}
	}
	return f.copyRes, f.copyErr
}
