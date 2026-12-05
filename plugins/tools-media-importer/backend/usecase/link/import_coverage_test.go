package link

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/random"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/queuetest"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
)

type syncingVault struct {
	*hosttest.Vault
	texts *hosttest.Texts
}

func (v syncingVault) Create(ctx context.Context, path string, content []byte) error {
	if err := v.Vault.Create(ctx, path, content); err != nil {
		return err
	}
	v.texts.WriteFile(path, content)
	return nil
}

// syncedLinks is the links over a vault whose writes reach the texts at once: the vault, its texts, the queue of
// the tasks and the fetcher the links use.
type syncedLinks struct {
	links   *testLinks
	vault   *hosttest.Vault
	texts   *hosttest.Texts
	queue   *queuetest.Log
	fetcher *stubFetcher
}

func createSyncTestLinks(t *testing.T) syncedLinks {
	t.Helper()
	v := hosttest.New("Mills")
	texts := hosttest.NewTexts(v.Vault().ID, "plug")
	texts.SetStore("plug", v.Store())
	sv := syncingVault{Vault: v, texts: texts}
	q := queuetest.NewLog()
	sf := &stubFetcher{
		canCopy:   true,
		meta:      fetch.Metadata{Bytes: 4},
		text:      fetch.Text{Producer: "article", Title: "T", Prose: "body"},
		copyRes:   fetch.Copy{MediaType: "video/mp4", Extension: ".mp4"},
		copyBytes: []byte("data"),
	}
	l := newTestLinks(Host{
		PluginID: "plug",
		GetVault: func(domain.VaultID) Vault { return Vault{Files: sv, Writer: sv, Feed: v} },
		Store:    func(domain.VaultID) Folder { return Folder{Files: v.Store(), Writer: v.Store()} },
		GetTexts: func(domain.VaultID) Texts { return texts },
		Queue:    q,
		Clock:    newFakeClock(time.Unix(1_700_000_000, 0)),
		Entropy:  random.Entropy{},
	}, func() ports.Fetcher { return sf }, func() fetch.Settings { return fetch.Settings{} })
	return syncedLinks{links: l, vault: v, texts: texts, queue: q, fetcher: sf}
}

func TestImportURLSuccessAndErrors(t *testing.T) {
	ctx := t.Context()
	synced := createSyncTestLinks(t)
	l, q := synced.links, synced.queue
	defer l.Close()

	// Invalid URL fails before creating any note.
	if _, err := l.ImportURL(ctx, ImportRequest{URL: "not-a-url"}); err == nil {
		t.Fatal("ImportURL(invalid) returned nil error")
	}

	// Valid URL with text and video download.
	res, err := l.ImportURL(ctx, ImportRequest{
		Folder:              "inbox",
		URL:                 "https://www.youtube.com/watch?v=tidalmill01",
		ShouldDownloadVideo: true,
	})
	if err != nil {
		t.Fatalf("ImportURL: %v", err)
	}
	if !res.HasText || res.Title != "T" || res.Producer != "article" || res.Bytes != len("body") {
		t.Errorf("ImportResult = %+v", res)
	}
	if res.DownloadTaskID == "" || res.DownloadError != "" || res.Error != "" {
		t.Errorf("ImportResult download fields = %+v", res)
	}
	q.WaitForEnd(t, res.DownloadTaskID)

	// Non-copyable URL records DownloadError; text fetch error records Error and keeps note.
	syncedAgain := createSyncTestLinks(t)
	l2, sf2 := syncedAgain.links, syncedAgain.fetcher
	defer l2.Close()
	sf2.canCopy = false
	sf2.textErr = errors.New("fetch failed")
	res2, err := l2.ImportURL(ctx, ImportRequest{
		URL:                 "https://example.com/article",
		ShouldDownloadVideo: true,
	})
	if err != nil {
		t.Fatalf("ImportURL(non-copyable): %v", err)
	}
	if res2.Path == "" || !strings.Contains(res2.Error, "fetch failed") {
		t.Errorf("ImportResult = %+v, want path and fetch error", res2)
	}
	if res2.DownloadError != ErrNotCopyable.Error() || res2.DownloadTaskID != "" {
		t.Errorf("DownloadError = %q, DownloadTaskID = %q", res2.DownloadError, res2.DownloadTaskID)
	}
}

func TestFindOrCreateBranches(t *testing.T) {
	ctx := t.Context()
	hooked := createTestLinks()
	l, v, hv := hooked.links, hooked.vault, hooked.hookedVault
	defer l.Close()

	// Creates a new note, then finds it on a second call.
	first, isFound, err := l.FindOrCreate(ctx, "", "links", "https://example.com/one")
	if err != nil || isFound {
		t.Fatalf("FindOrCreate(first) = %+v, %v, %v", first, isFound, err)
	}
	second, isFound, err := l.FindOrCreate(ctx, "", "links", "https://example.com/one")
	if err != nil || !isFound || second.Path != first.Path {
		t.Fatalf("FindOrCreate(second) = %+v, %v, %v", second, isFound, err)
	}

	// Non-link file already sitting at the target filename returns an error naming the path.
	name, _, err := domain.CreateFilename("https://example.com/taken")
	if err != nil {
		t.Fatal(err)
	}
	takenPath := "links/" + name + domain.NoteExtension
	if err := v.Create(ctx, takenPath, []byte("# Plain note\n")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.FindOrCreate(ctx, "", "links", "https://example.com/taken"); err == nil || !strings.Contains(err.Error(), takenPath) {
		t.Errorf("FindOrCreate(occupied) = %v, want error naming %s", err, takenPath)
	}

	// ListPathsOfType error propagates from findByAddress.
	hv.getPathsErr = errors.New("index failed")
	if _, _, err := l.FindOrCreate(ctx, "", "links", "https://example.com/two"); err == nil {
		t.Error("FindOrCreate(list error) returned nil error")
	}
}

func TestCreateLinksSkipsNonURLsAndCollectsFailures(t *testing.T) {
	ctx := t.Context()
	hooked := createTestLinks()
	l, hv := hooked.links, hooked.hookedVault
	defer l.Close()

	paths, failed := l.CreateLinks(ctx, "links", []string{
		"not-a-url",
		"https://example.com/dup",
		"https://example.com/dup",
	})
	if len(paths) != 1 || len(failed) != 0 {
		t.Errorf("CreateLinks = paths:%v failed:%v, want 1 path and 0 failed", paths, failed)
	}

	hv.getPathsErr = errors.New("boom")
	paths, failed = l.CreateLinks(ctx, "links", []string{"https://example.com/fail"})
	if len(paths) != 0 || !slices.Equal(failed, []string{"https://example.com/fail"}) {
		t.Errorf("CreateLinks(error) = paths:%v failed:%v", paths, failed)
	}
}

func TestStartTextFetchStartCopyAndTextReaders(t *testing.T) {
	ctx := t.Context()
	synced := createSyncTestLinks(t)
	l, q, sf := synced.links, synced.queue, synced.fetcher
	defer l.Close()

	made, err := l.Create(ctx, "", "", "https://example.com/story")
	if err != nil {
		t.Fatal(err)
	}

	// Before fetch, GetTextInfo and ReadArticle return empty values.
	info, err := l.GetTextInfo(ctx, made)
	if err != nil || info != (TextInfo{}) {
		t.Errorf("GetTextInfo(before) = %+v, %v", info, err)
	}
	article, err := l.ReadArticle(ctx, made)
	if err != nil || article != "" {
		t.Errorf("ReadArticle(before) = %q, %v", article, err)
	}

	// StartTextFetch blocks concurrent call with ErrBeingFetched.
	started := make(chan struct{})
	release := make(chan struct{})
	sf.onText = func(context.Context) (fetch.Text, error) {
		close(started)
		<-release
		return fetch.Text{Producer: "article", Title: "Story", Prose: "Once upon a time"}, nil
	}
	if err := l.StartTextFetch(ctx, made); err != nil {
		t.Fatalf("StartTextFetch: %v", err)
	}
	<-started
	if err := l.StartTextFetch(ctx, made); !errors.Is(err, ErrBeingFetched) {
		t.Errorf("concurrent StartTextFetch = %v, want ErrBeingFetched", err)
	}
	close(release)
	q.WaitForEnd(t, getTaskID("text", made.Vault, made.Path))

	info, err = l.GetTextInfo(ctx, made)
	if err != nil || info.Title != "Story" || info.Producer != "article" {
		t.Errorf("GetTextInfo(after) = %+v, %v", info, err)
	}
	article, err = l.ReadArticle(ctx, made)
	if err != nil || article != "Once upon a time" {
		t.Errorf("ReadArticle(after) = %q, %v", article, err)
	}

	// Error branches of GetTextInfo, reportTask, endTask, and newEntropyReader.
	hookedAgain := createTestLinks()
	l2, hs, hq := hookedAgain.links, hookedAgain.hookedStore, hookedAgain.hookedQueue
	defer l2.Close()
	hs.readErr = func(string) error { return errors.New("read fail") }
	if _, err := l2.GetTextInfo(ctx, made); err == nil {
		t.Error("GetTextInfo(readErr) returned nil error")
	}

	var reported []string
	var repMu sync.Mutex
	l2.Background.report = func(what string, _ error) {
		repMu.Lock()
		reported = append(reported, what)
		repMu.Unlock()
	}
	hq.reportErr = errors.New("report failed")
	hq.finishErr = errors.New("finish failed")
	l2.reportTask(ctx, host.Task{ID: "t1"})
	l2.endTask(ctx, host.Task{ID: "t1"}, nil)
	if len(reported) != 2 {
		t.Errorf("reported errors = %v, want 2", reported)
	}
	if r := newEntropyReader(nil); r != nil {
		t.Errorf("newEntropyReader(nil) = %v, want nil", r)
	}
}

func TestConfigureStartsReviewWhenAutomaticTurnsOn(t *testing.T) {
	ctx := t.Context()
	v := hosttest.New("Vault")
	texts := hosttest.NewTexts(v.Vault().ID, "plug")
	texts.SetStore("plug", v.Store())
	sv := syncingVault{Vault: v, texts: texts}
	q := queuetest.NewLog()
	sf := &stubFetcher{
		text: fetch.Text{Producer: "article", Title: "Auto", Prose: "auto text"},
	}
	var mu sync.Mutex
	auto := false
	l := newTestLinks(Host{
		PluginID: "plug",
		GetVault: func(domain.VaultID) Vault { return Vault{Files: sv, Writer: sv, Feed: v} },
		Store:    func(domain.VaultID) Folder { return Folder{Files: v.Store(), Writer: v.Store()} },
		GetTexts: func(domain.VaultID) Texts { return texts },
		Queue:    q,
		Clock:    newFakeClock(time.Unix(1_700_000_000, 0)),
		Entropy:  random.Entropy{},
	}, func() ports.Fetcher { return sf }, func() fetch.Settings {
		mu.Lock()
		defer mu.Unlock()
		return fetch.Settings{IsTextDownloadAutomatic: auto}
	})
	defer l.Close()

	made, err := l.Create(ctx, "", "", "https://example.com/auto")
	if err != nil {
		t.Fatal(err)
	}

	// First Configure sets isConfigured without triggering review.
	l.Configure(ctx, func() {})
	// Second Configure turns automatic download on -> triggers full review.
	l.Configure(ctx, func() {
		mu.Lock()
		auto = true
		mu.Unlock()
	})
	q.WaitForEnd(t, getTaskID("text", made.Vault, made.Path))

	article, err := l.ReadArticle(ctx, made)
	if err != nil || article != "auto text" {
		t.Errorf("ReadArticle after Configure = %q, %v, want %q", article, err, "auto text")
	}
}
