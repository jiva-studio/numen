package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/webpage"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/testsupport/downloadtest"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/link"
)

// The fake pages the importer's tool is tested against, in addition to videoAddress.
const (
	articleAddress = "https://tides.example/articles/mill-ponds"
	articleTitle   = "Mill ponds of the estuary"
	articleProse   = "A mill pond fills on the flood tide and drives the wheel on the ebb."
	silentAddress  = "https://tides.example/blank"
	brokenAddress  = "https://tides.example/broken"
)

// fakeSites returns videoAddress through the mock downloader and the fake pages itself, with
// no network.
type fakeSites struct {
	video ports.Fetcher
}

func (s fakeSites) isVideo(address string) bool { return strings.Contains(address, "youtube.com") }

func (s fakeSites) CanCopy(address string) bool {
	return s.isVideo(address) && s.video.CanCopy(address)
}

func (s fakeSites) GetDownloadModel(ctx context.Context, address string) fetch.Model {
	if s.isVideo(address) {
		return s.video.GetDownloadModel(ctx, address)
	}
	return fetch.Model{Tool: "invented", Version: "1", Producer: "article"}
}

func (s fakeSites) GetMetadata(ctx context.Context, address string) (fetch.Metadata, error) {
	if s.isVideo(address) {
		return s.video.GetMetadata(ctx, address)
	}
	return fetch.Metadata{Title: articleTitle}, nil
}

func (s fakeSites) GetText(ctx context.Context, address string, want fetch.PreferredCaptions) (fetch.Text, error) {
	switch {
	case s.isVideo(address):
		return s.video.GetText(ctx, address, want)
	case address == silentAddress:
		return fetch.Text{}, fetch.ErrNothingDownloaded
	case address == brokenAddress:
		return fetch.Text{}, errors.New("the server returned 503 Service Unavailable")
	default:
		return fetch.Text{Producer: "article", Title: articleTitle, Prose: articleProse}, nil
	}
}

func (s fakeSites) Download(ctx context.Context, address string, media fetch.Media, into io.Writer) (fetch.Copy, error) {
	return s.video.Download(ctx, address, media, into)
}

func newImportFixture(t *testing.T) *fixture {
	t.Helper()
	return newFixture(t, fakeSites{video: downloadtest.NewMock(webpage.New())})
}

// importArguments is the arguments of url_import with the tool's JSON keys.
type importArguments struct {
	URL           string `json:"url"`
	Folder        string `json:"folder,omitempty"`
	DownloadVideo bool   `json:"downloadVideo,omitempty"`
}

// importAnswer is the result of url_import with the tool's JSON keys.
type importAnswer struct {
	Path           string `json:"path"`
	Title          string `json:"title"`
	Producer       string `json:"producer"`
	Bytes          int    `json:"bytes"`
	HasText        bool   `json:"hasText"`
	Error          string `json:"error"`
	DownloadTaskID string `json:"downloadTaskId"`
	DownloadError  string `json:"downloadError"`
}

func (s *fixture) callImport(t *testing.T, vault, arguments string) *tools.CallResponse {
	t.Helper()
	res, err := s.registry.InvokeTool(t.Context(), tools.Call{VaultID: vault, Name: "url_import", Arguments: []byte(arguments)})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (s *fixture) importURL(t *testing.T, vault string, in importArguments) importAnswer {
	t.Helper()
	arguments, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	res := s.callImport(t, vault, string(arguments))
	if res.GetResult().GetIsError() {
		t.Fatalf("url_import of %s in %s was rejected: %s", in.URL, vault, res.GetResult().GetText())
	}
	var out importAnswer
	if err := json.Unmarshal(res.GetResult().GetStructured(), &out); err != nil {
		t.Fatalf("decode the result %q: %v", res.GetResult().GetStructured(), err)
	}
	return out
}

func TestRegistryListsURLImportAsAWritingTool(t *testing.T) {
	s := newImportFixture(t)

	listing, err := s.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	infos := listing.Tools
	if len(infos) != 1 || infos[0].GetName() != "url_import" {
		t.Fatalf("the registry lists %+v, want url_import alone", infos)
	}
	if infos[0].GetEffect() != tools.ReadWrite {
		t.Errorf("url_import has effect %v, want ReadWrite", infos[0].GetEffect())
	}
}

func TestURLImportRequiresOutboundNetwork(t *testing.T) {
	s := newImportFixture(t)

	listing, err := s.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(listing.Tools) != 1 {
		t.Fatalf("the registry lists %+v, want url_import alone", listing.Tools)
	}
	if requires := listing.Tools[0].GetRequires(); !slices.Contains(requires, "link:open") {
		t.Errorf("url_import requires %q, want link:open among them", requires)
	}
}

func TestURLImportMakesTheNoteInTheFolderAndReportsTheArticle(t *testing.T) {
	s := newImportFixture(t)

	out := s.importURL(t, "Mills", importArguments{URL: articleAddress, Folder: "sources/tides"})

	if want := (importAnswer{Path: out.Path, Title: articleTitle, Producer: "article", Bytes: len(articleProse), HasText: true}); out != want {
		t.Errorf("url_import returned %+v, want %+v", out, want)
	}
	if !strings.HasPrefix(out.Path, "sources/tides/") || !strings.HasSuffix(out.Path, ".md") {
		t.Errorf("the note is at %q, want a note in sources/tides", out.Path)
	}
	if notes := s.mills.Vault.ListPaths(); !slices.Equal(notes, []string{out.Path}) {
		t.Errorf("the vault has the notes %v, want %s alone", notes, out.Path)
	}
}

func TestURLImportReportsTheCaptionsOfAVideo(t *testing.T) {
	s := newImportFixture(t)

	out := s.importURL(t, "Mills", importArguments{URL: videoAddress})
	s.work.Close()

	if out.Title != "Tidal mill at work" || out.Producer != "captions" || out.Bytes <= 0 || !out.HasText || out.Error != "" {
		t.Errorf("url_import returned %+v, want the captions of the video", out)
	}
	if strings.Contains(out.Path, "/") {
		t.Errorf("the note is at %q, want it at the root with no folder named", out.Path)
	}
	if copies := listCopies(t, s.mills.Folder); len(copies) != 0 || out.DownloadTaskID != "" || out.DownloadError != "" {
		t.Errorf("url_import returned %+v with the copies %v, want no download", out, copies)
	}
}

func TestURLImportReportsAnAddressThatPublishesNothing(t *testing.T) {
	s := newImportFixture(t)

	res := s.callImport(t, "Mills", `{"url":"`+silentAddress+`"}`)

	notes := s.mills.Vault.ListPaths()
	if len(notes) != 1 || string(res.GetResult().GetStructured()) != `{"path":"`+notes[0]+`","hasText":false}` {
		t.Errorf("url_import returned %s with the notes %v, want the note and no text", res.GetResult().GetStructured(), notes)
	}
}

func TestURLImportReportsAFailedFetchAndKeepsTheNote(t *testing.T) {
	s := newImportFixture(t)

	out := s.importURL(t, "Mills", importArguments{URL: brokenAddress})

	if !strings.Contains(out.Error, "503") || out.HasText {
		t.Errorf("url_import returned %+v, want the failure of the fetch", out)
	}
	if _, isKept := s.mills.Vault.ReadContent(out.Path); !isKept {
		t.Errorf("the note %q is not in the vault after the failed fetch", out.Path)
	}
}

func TestURLImportFailsForAnAddressThatIsNotHTTP(t *testing.T) {
	s := newImportFixture(t)

	res := s.callImport(t, "Mills", `{"url":"not-a-url"}`)

	if !res.GetResult().GetIsError() {
		t.Errorf("not-a-url returned %s, want an error", res.GetResult().GetStructured())
	}
}

func TestURLImportRejectsACallWithoutAVault(t *testing.T) {
	s := newImportFixture(t)

	res := s.callImport(t, "", `{"url":"`+articleAddress+`"}`)

	if !res.GetResult().GetIsError() {
		t.Errorf("a call with no vault returned %s, want an error", res.GetResult().GetStructured())
	}
	if notes := s.mills.Vault.ListPaths(); len(notes) != 0 {
		t.Errorf("the vault has the notes %v, want none", notes)
	}
}

func TestURLImportDownloadsTheVideoInTheVaultOfTheCall(t *testing.T) {
	s := newImportFixture(t)

	out := s.importURL(t, "Chemistry", importArguments{URL: videoAddress, DownloadVideo: true})

	if want := "copy:Chemistry:" + out.Path; out.DownloadTaskID != want || out.DownloadError != "" {
		t.Fatalf("url_import returned %+v, want the task %s", out, want)
	}
	s.queue.WaitForEnd(t, out.DownloadTaskID)
	if copies := listCopies(t, s.chemistry.Folder); len(copies) != 1 {
		t.Errorf("Chemistry has the copies %v, want one", copies)
	}
	if notes := s.mills.Vault.ListPaths(); len(notes) != 0 {
		t.Errorf("Mills has the notes %v, want none", notes)
	}
}

func TestURLImportReportsAnAddressNothingCopies(t *testing.T) {
	s := newImportFixture(t)

	out := s.importURL(t, "Mills", importArguments{URL: articleAddress, DownloadVideo: true})

	if out.DownloadError != link.ErrNotCopyable.Error() || out.DownloadTaskID != "" {
		t.Errorf("url_import returned %+v, want the reason no copy was started", out)
	}
}

func TestTheImportToolHasItsInstructions(t *testing.T) {
	s := newImportFixture(t)

	listing, err := s.registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	sentences := getToolSentences(listing, "url_import")
	if len(sentences) == 0 {
		t.Fatal("url_import lists no instructions")
	}
	if !strings.Contains(strings.Join(sentences, " "), "url_import") {
		t.Errorf("no instruction of url_import names it: %q", sentences)
	}
	for _, sentence := range sentences {
		if !isOneSentence(sentence) {
			t.Errorf("an instruction of url_import is not one sentence: %q", sentence)
		}
	}
}
