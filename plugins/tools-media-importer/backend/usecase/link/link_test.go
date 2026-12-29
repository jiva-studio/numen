package link_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/address"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/link"
)

const pluginID = "md.numen.tools.media.importer"

const (
	articleAddress = "https://tidal-mills.example/history/rance"
	videoAddress   = "https://videos.example/watch?v=tidalmill01"
	silentAddress  = "https://quiet.example/"
)

// sites publishes an article at one address, a captioned video at another, and nothing at a third.
// With started and gate set, a download signals started once it begins and waits for gate to close.
type sites struct {
	texts       atomic.Int32
	failAt      int
	beforeGate  int
	clip        []byte
	media       []fetch.Media
	started     chan struct{}
	startedOnce sync.Once
	gate        chan struct{}
	sound       fetch.Copy
	prose       string
	textErr     error
}

func (s *sites) CanCopy(address string) bool { return address == videoAddress }

func (s *sites) GetDownloadModel(context.Context, string) fetch.Model {
	return fetch.Model{Tool: "sites", Version: "1"}
}

func (s *sites) GetMetadata(context.Context, string) (fetch.Metadata, error) {
	return fetch.Metadata{Bytes: int64(len(s.clip))}, nil
}

func (s *sites) GetText(_ context.Context, address string, _ fetch.PreferredCaptions) (fetch.Text, error) {
	s.texts.Add(1)
	if s.textErr != nil {
		return fetch.Text{}, s.textErr
	}
	switch address {
	case articleAddress:
		prose := cmp.Or(s.prose, "A tidal mill stored seawater behind a sluice gate.")
		return fetch.Text{Producer: "article", Title: "Tidal Mills", Prose: prose}, nil
	case videoAddress:
		return fetch.Text{Producer: "captions", Cues: []fetch.Cue{
			{Text: "The tide comes in.", From: 0, To: 1500},
			{Text: "The wheel turns.", From: 1500, To: 3000},
		}}, nil
	}
	return fetch.Text{}, fetch.ErrNothingDownloaded
}

func (s *sites) Download(_ context.Context, _ string, media fetch.Media, into io.Writer) (fetch.Copy, error) {
	s.media = append(s.media, media)
	rest := s.clip
	if s.beforeGate > 0 {
		if _, err := into.Write(s.clip[:s.beforeGate]); err != nil {
			return fetch.Copy{}, err
		}
		rest = s.clip[s.beforeGate:]
	}
	if s.gate != nil {
		s.startedOnce.Do(func() { close(s.started) })
		<-s.gate
	}
	if s.failAt > 0 {
		if _, err := into.Write(s.clip[:s.failAt]); err != nil {
			return fetch.Copy{}, err
		}
		return fetch.Copy{}, errors.New("the site hung up")
	}
	_, err := into.Write(rest)
	if media == fetch.MediaAudio && s.sound.Extension != "" {
		return s.sound, err
	}
	if media == fetch.MediaAudio {
		return fetch.Copy{MediaType: "audio/mp4", Extension: ".m4a"}, err
	}
	return fetch.Copy{MediaType: "video/mp4", Extension: ".mp4"}, err
}

// world is the links over the vault Mills and the sites they fetch from.
type world struct {
	spaces *testsupport.Spaces
	vault  *testsupport.Vault
	feed   *testsupport.Feed
	store  *testsupport.Folder
	texts  *testsupport.Texts
	queue  *testsupport.Queue
	sites  *sites
	links  *link.TestLinks
	limit  int64

	isTextAutomatic atomic.Bool
}

func newWorld(t *testing.T, others ...domain.VaultID) *world {
	t.Helper()
	mills := testsupport.NewSpace("Mills", pluginID)
	beside := make([]*testsupport.Space, 0, len(others))
	for _, id := range others {
		beside = append(beside, testsupport.NewSpace(id, pluginID))
	}
	w := &world{
		spaces: testsupport.NewSpaces(mills, beside...),
		vault:  mills.Vault, feed: mills.Feed, store: mills.Folder, texts: mills.Texts,
		queue: testsupport.NewQueue(), sites: &sites{clip: bytes.Repeat([]byte("frame "), 1000)},
	}
	w.links = w.openLinks(t)
	return w
}

func (w *world) openLinks(t *testing.T) *link.TestLinks {
	t.Helper()
	links := link.NewTestLinks(link.NewTestHost(w.spaces, w.queue),
		func() ports.Fetcher { return w.sites },
		func() fetch.Settings {
			return fetch.Settings{CopyMaxSize: w.limit, IsTextDownloadAutomatic: w.isTextAutomatic.Load()}
		})
	t.Cleanup(links.Close)
	return links
}

func (w *world) create(t *testing.T, address string) link.Link {
	t.Helper()
	return w.createIn(t, "links", address)
}

func (w *world) createIn(t *testing.T, folder, address string) link.Link {
	t.Helper()
	made, err := w.links.Create(t.Context(), "", folder, address)
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func (w *world) readProperty(t *testing.T, path, key string) string {
	t.Helper()
	content, _ := w.vault.ReadContent(path)
	note := markdown.Parse(domain.FileStat{Path: path}, []byte(content))
	value, isText := note.Frontmatter[key].(string)
	if !isText {
		return ""
	}
	return value
}

func (w *world) requireVersion(t *testing.T, made link.Link, kind domain.TextKind, text string) {
	t.Helper()
	want := host.TextPut{
		Path: made.Path, Key: made.Key, SourceProperty: domain.TextSourceProperty{Key: "url", Value: made.URL}, Kind: kind,
	}
	puts := w.texts.ListPuts()
	if len(puts) != 1 {
		t.Fatalf("the versions put are %+v, want one", puts)
	}
	want.Segments = puts[0].Segments
	if !reflect.DeepEqual(puts[0], want) {
		t.Errorf("the version put is %+v, want %+v", puts[0], want)
	}
	if content := getTextLines(t, want.Segments); content != text {
		t.Errorf("the text is %s, want %s", content, text)
	}
}

// getTextLines returns the segments as JSON, one a line.
func getTextLines(t *testing.T, segments []domain.TextSegment) string {
	t.Helper()
	var lines strings.Builder
	for _, segment := range segments {
		line, err := json.Marshal(struct {
			Text     string          `json:"text"`
			Heading  string          `json:"heading,omitempty"`
			Selector json.RawMessage `json:"selector,omitempty"`
		}{segment.Text, segment.Heading, json.RawMessage(segment.Selector)})
		if err != nil {
			t.Fatal(err)
		}
		lines.Write(append(line, '\n'))
	}
	return lines.String()
}

func TestCreateMakesANoteOfTypeLinkWithTheAddress(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, articleAddress)

	if !strings.HasPrefix(made.Path, "links/") || !strings.HasSuffix(made.Path, ".md") {
		t.Errorf("the link is filed at %s", made.Path)
	}
	if want := "8b233f30df0e01b2cd8818df1b267534cfcd030edb7cfa3cba2e865624d18f36"; made.Key != want {
		t.Errorf("the files of the link are named %q, want the hash of its address %s", made.Key, want)
	}
	content, _ := w.vault.ReadContent(made.Path)
	if !strings.Contains(content, "type: link\n") || !strings.Contains(content, "url: "+articleAddress+"\n") {
		t.Errorf("the note holds %q", content)
	}
	read, err := w.links.Read(t.Context(), made.Path)
	if err != nil || read != made {
		t.Errorf("the link reads back as %+v (%v), want %+v", read, err, made)
	}
	if _, err := w.links.Create(t.Context(), "", "links", articleAddress); !errors.Is(err, host.ErrAlreadyExists) {
		t.Errorf("a second link of one address was answered %v", err)
	}
	if _, err := w.links.Create(t.Context(), "", "", "file:///etc/passwd"); !errors.Is(err, address.ErrNotAURL) {
		t.Errorf("a file address was answered %v", err)
	}
	w.vault.WriteFile("notes/plain.md", "---\ntype: deck\nurl: https://a.example/\n---\n")
	if _, err := w.links.Read(t.Context(), "notes/plain.md"); !errors.Is(err, link.ErrNotALink) {
		t.Errorf("a note of another type was read as a link: %v", err)
	}
}

func TestAnArticleIsThePlainTextVersionOfItsLink(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, articleAddress)

	if err := w.links.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}

	w.requireVersion(t, made, "article", `{"text":"A tidal mill stored seawater behind a sluice gate."}`+"\n")
	if tasks := w.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("tasks are left shown: %+v", tasks)
	}
}

func TestCaptionsAreTheTimedTextVersionOfTheirLink(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, videoAddress)

	if err := w.links.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}

	w.requireVersion(t, made, "captions", `{"text":"The tide comes in.\n","selector":{"t":[0,1.5]}}
{"text":"The wheel turns.\n","selector":{"t":[1.5,3]}}
`)
}

func TestFetchText_AsksAnEmptyAddressOnEachRun(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, silentAddress)

	for range 2 {
		if err := w.links.FetchText(t.Context(), made); err != nil {
			t.Fatal(err)
		}
	}
	if count := w.sites.texts.Load(); count != 2 {
		t.Errorf("the address was asked %d times, want twice", count)
	}
	if puts := w.texts.ListPuts(); len(puts) != 0 {
		t.Errorf("an address that publishes nothing has versions %+v", puts)
	}
}

func TestCopyWritesTheVideoToTheKeyFile(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, videoAddress)

	size, err := w.links.Copy(t.Context(), made, fetch.MediaVideo)
	if err != nil {
		t.Fatal(err)
	}
	if size != int64(len(w.sites.clip)) {
		t.Errorf("the copy came to %d bytes, want %d", size, len(w.sites.clip))
	}
	copied, err := w.store.Read(t.Context(), made.Key+".video.mp4")
	if err != nil || !bytes.Equal(copied, w.sites.clip) {
		t.Errorf("the folder keeps %d bytes (%v)", len(copied), err)
	}
	if _, err := w.store.Read(t.Context(), made.Key+".part"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("the copy arriving is left: %v", err)
	}
	if again, err := w.links.Copy(t.Context(), made, fetch.MediaVideo); err != nil || again != size || len(w.sites.media) != 1 {
		t.Errorf("a second copy came to %d bytes (%v) and asked the site %v", again, err, w.sites.media)
	}
	if err := w.links.DeleteCopy(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	if _, err := w.store.Read(t.Context(), made.Key+".video.mp4"); !errors.Is(err, host.ErrNotExist) {
		t.Errorf("a deleted copy is still kept: %v", err)
	}
	if got := w.readProperty(t, made.Path, "media"); got != "" {
		t.Errorf("the note of a deleted copy holds media %q", got)
	}
}

func TestCopyDeletesThePartialFileOnFailure(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, videoAddress)

	w.sites.failAt = 100
	if _, err := w.links.Copy(t.Context(), made, fetch.MediaVideo); err == nil {
		t.Fatal("a copy the site hung up on was kept")
	}
	w.sites.failAt = 0
	w.limit = 100
	if _, err := w.links.Copy(t.Context(), made, fetch.MediaVideo); !errors.Is(err, link.ErrTooLarge) {
		t.Errorf("a copy past the limit was answered %v", err)
	}
	files, err := w.store.List(t.Context())
	if err != nil || len(files) != 0 {
		t.Errorf("the folder keeps %+v (%v)", files, err)
	}
	tasks := w.queue.ListTasks()
	if len(tasks) != 1 || tasks[0].FailureReason == "" || tasks[0].Detail != made.Path {
		t.Errorf("the failure is shown as %+v", tasks)
	}
	if _, err := w.links.Copy(t.Context(), w.create(t, articleAddress), fetch.MediaVideo); !errors.Is(err, link.ErrNotCopyable) {
		t.Errorf("an article was copied: %v", err)
	}
}

func TestTheFolderKeepsTheRecordsOfTheTextsAlone(t *testing.T) {
	w := newWorld(t)
	for _, made := range []link.Link{w.create(t, articleAddress), w.create(t, videoAddress)} {
		if err := w.links.FetchText(t.Context(), made); err != nil {
			t.Fatal(err)
		}
	}
	files, err := w.store.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range files {
		if !strings.HasSuffix(one.Name, ".json") {
			t.Errorf("the folder keeps %s", one.Name)
		}
	}
}

func TestFetchTextFetchesADeletedTextAgain(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, articleAddress)
	if err := w.links.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	w.texts.RemoveVersions(made.Path)

	if err := w.links.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}

	w.requireVersion(t, made, "article", `{"text":"A tidal mill stored seawater behind a sluice gate."}`+"\n")
}

func (w *world) edit(t *testing.T, made link.Link) link.Link {
	t.Helper()
	content, _ := w.vault.ReadContent(made.Path)
	content += "Seen on a visit to the estuary.\n"
	w.vault.WriteFile(made.Path, content)
	edited, err := w.links.Read(t.Context(), made.Path)
	if err != nil {
		t.Fatal(err)
	}
	return edited
}

func TestTheCopyFollowsAnEditOfTheNote(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, videoAddress)
	size, err := w.links.Copy(t.Context(), made, fetch.MediaVideo)
	if err != nil {
		t.Fatal(err)
	}
	edited := w.edit(t, made)

	if again, err := w.links.Copy(t.Context(), edited, fetch.MediaVideo); err != nil || again != size || len(w.sites.media) != 1 {
		t.Errorf("the copy of the edited note came to %d bytes (%v) and asked the site %v, want %d", again, err, w.sites.media, size)
	}
}

func TestCopyWritesTheAddressOfTheMediaIntoTheNote(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, videoAddress)

	if _, err := w.links.Copy(t.Context(), made, fetch.MediaVideo); err != nil {
		t.Fatal(err)
	}

	if want, got := "plugin://"+pluginID+"/"+made.Key+".video.mp4", w.readProperty(t, made.Path, "media"); got != want {
		t.Errorf("the note holds media %q, want %q", got, want)
	}
	read, err := w.links.Read(t.Context(), made.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.links.DeleteCopy(t.Context(), read); err != nil {
		t.Fatal(err)
	}
	if got := w.readProperty(t, made.Path, "media"); got != "" {
		t.Errorf("after the deletion the note holds media %q", got)
	}
}

func TestTheTextIsMadeFromTheURLAsTheNoteWritesIt(t *testing.T) {
	w := newWorld(t)
	const written = "https://Tidal-Mills.example/history/rance#gates"
	w.vault.WriteFile("links/mill.md", "---\ntype: link\nurl: "+written+"\n---\n")
	found, err := w.links.Read(t.Context(), "links/mill.md")
	if err != nil {
		t.Fatal(err)
	}

	if err := w.links.FetchText(t.Context(), found); err != nil {
		t.Fatal(err)
	}

	if found.Address != articleAddress || found.URL != written {
		t.Errorf("the link is %+v, want the address %s and the url %s", found, articleAddress, written)
	}
	w.requireVersion(t, found, "article", `{"text":"A tidal mill stored seawater behind a sluice gate."}`+"\n")
}

func TestCopyRecordsNoVersion(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, videoAddress)
	if err := w.links.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}

	read, err := w.links.Read(t.Context(), made.Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.links.Copy(t.Context(), read, fetch.MediaVideo); err != nil {
		t.Fatal(err)
	}
	if puts := w.texts.ListPuts(); len(puts) != 1 {
		t.Errorf("the versions put are %+v, want the one of the text", puts)
	}
}

func TestCreateWritesThePageThatFramesThePlayer(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, "https://www.youtube.com/watch?v=tidalmill01")

	if want, got := "plugin://"+pluginID+"/"+made.Key+".html", w.readProperty(t, made.Path, "page"); got != want {
		t.Fatalf("the note holds page %q, want %q", got, want)
	}
	page, err := w.store.Read(t.Context(), made.Key+".html")
	if err != nil || !strings.Contains(string(page), "https://www.youtube-nocookie.com/embed/tidalmill01") {
		t.Errorf("the page reads %q (%v)", page, err)
	}
	if article := w.create(t, articleAddress); w.readProperty(t, article.Path, "page") != "" {
		t.Errorf("an article holds page %q", w.readProperty(t, article.Path, "page"))
	}
}

func TestFetchTextAfterACopyFetchesTheText(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, videoAddress)
	if _, err := w.links.Copy(t.Context(), made, fetch.MediaVideo); err != nil {
		t.Fatal(err)
	}

	if err := w.links.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	if count := w.sites.texts.Load(); count != 1 {
		t.Errorf("the address was asked %d times for text, want once", count)
	}
}

func TestALinkOfTheShownVaultCarriesItsIdentity(t *testing.T) {
	w := newWorld(t)
	made := w.create(t, articleAddress)
	read, err := w.links.Read(t.Context(), made.Path)
	if err != nil {
		t.Fatal(err)
	}
	if made.Vault != "Mills" || read.Vault != "Mills" {
		t.Errorf("the link is made in %q and read in %q, want Mills both times", made.Vault, read.Vault)
	}
}

// The copy is kept by the address, not by the note: a note of the address made again after the first
// was deleted points at the copy kept from before.
func TestCopyOfAStoredVideoSetsTheMediaOfANewNote(t *testing.T) {
	w := newWorld(t)
	first := w.create(t, videoAddress)
	if _, err := w.links.Copy(t.Context(), first, fetch.MediaVideo); err != nil {
		t.Fatal(err)
	}
	w.vault.Remove(first.Path)
	again := w.create(t, videoAddress)

	if _, err := w.links.Copy(t.Context(), again, fetch.MediaVideo); err != nil {
		t.Fatal(err)
	}

	if want, got := "plugin://"+pluginID+"/"+again.Key+".video.mp4", w.readProperty(t, again.Path, "media"); got != want {
		t.Errorf("the note made again holds media %q, want %q", got, want)
	}
}

func TestCopyInTwoVaultsOnTheSamePathReportsTwoTasks(t *testing.T) {
	w := newWorld(t, "Chemistry")

	const chunk = 1 << 20
	w.sites.clip = bytes.Repeat([]byte("a"), 2*chunk)
	w.sites.beforeGate = chunk
	w.sites.started = make(chan struct{})
	w.sites.gate = make(chan struct{})

	inMills := w.create(t, videoAddress)
	inChemistry, err := w.links.Create(t.Context(), "Chemistry", "links", videoAddress)
	if err != nil {
		t.Fatal(err)
	}
	if inMills.Path != inChemistry.Path {
		t.Fatalf("paths %q and %q, want the same path", inMills.Path, inChemistry.Path)
	}

	if size, isStarted, err := w.links.StartMediaCopy(t.Context(), inMills, fetch.MediaVideo); err != nil || !isStarted || size != 0 {
		t.Fatalf("StartMediaCopy in Mills: size=%d, started=%v, err=%v", size, isStarted, err)
	}
	<-w.sites.started

	if _, _, err := w.links.StartMediaCopy(t.Context(), inMills, fetch.MediaVideo); !errors.Is(err, link.ErrBeingFetched) {
		t.Fatalf("second StartMediaCopy in Mills returned %v, want %v", err, link.ErrBeingFetched)
	}
	if size, isStarted, err := w.links.StartMediaCopy(t.Context(), inChemistry, fetch.MediaVideo); err != nil || !isStarted || size != 0 {
		t.Fatalf("StartMediaCopy in Chemistry: size=%d, started=%v, err=%v", size, isStarted, err)
	}

	millsID := link.GetCopyTaskID("Mills", inMills.Path)
	chemID := link.GetCopyTaskID("Chemistry", inChemistry.Path)
	byID := map[string]host.Task{}
	for _, task := range w.queue.ListTasks() {
		byID[task.ID] = task
	}
	mTask, okM := byID[millsID]
	cTask, okC := byID[chemID]
	if !okM || !okC {
		t.Fatalf("tasks %+v, want both %s and %s", w.queue.ListTasks(), millsID, chemID)
	}
	if mTask.CompletedCount != chunk || mTask.TotalCount != 2*chunk || cTask.CompletedCount != 0 || cTask.TotalCount != 0 {
		t.Errorf("tasks %+v and %+v, want %d/%d in Mills and 0/0 in Chemistry", mTask, cTask, chunk, 2*chunk)
	}

	close(w.sites.gate)
	w.queue.WaitForEnd(t, millsID)
	w.queue.WaitForEnd(t, chemID)
	if tasks := w.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("tasks %+v after both copies ended", tasks)
	}
	w.links.Close()
	if size, isStarted, err := w.links.StartMediaCopy(t.Context(), inMills, fetch.MediaVideo); err != nil || isStarted || size != 2*chunk {
		t.Errorf("StartMediaCopy when already kept = (%d, %v, %v), want (%d, false, nil)", size, isStarted, err, 2*chunk)
	}
}
