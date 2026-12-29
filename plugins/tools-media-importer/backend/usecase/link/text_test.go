package link

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/linkrecord"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/linkjson"
)

func TestFetchTextRecordsWhatFetchedTheText(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")

	if err := s.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}

	raw, err := s.space.Folder.Read(t.Context(), made.Key+recordExt)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := linkjson.Codec{}.DecodeRecord(raw)
	want := linkrecord.Record{Address: "https://example.com/a", Title: "T", Producer: "article", Downloader: "tool v2", Kind: kindArticle}
	if err != nil || rec != want {
		t.Errorf("the record is %+v (%v), want %+v", rec, err, want)
	}
	if reports := s.queue.ListReports(); len(reports) != 1 || reports[0].CompletedCount != 0 || reports[0].TotalCount != 0 {
		t.Errorf("the task was reported as %+v, want once with nothing to count", reports)
	}
}

func TestAFetchOfTheTextThatFailsReturnsTheErrorAndLetsTheNextRun(t *testing.T) {
	boom := errors.New("the host is away")
	for name, fail := range map[string]func(s *stubbedLinks, key string, err error){
		"the site":                func(s *stubbedLinks, _ string, err error) { s.fetcher.textErr = err },
		"the read of the record":  func(s *stubbedLinks, key string, err error) { s.space.Folder.SetError("Read "+key+recordExt, err) },
		"the write of the record": func(s *stubbedLinks, key string, err error) { s.space.Folder.SetError("Write "+key+recordExt, err) },
		"the version":             func(s *stubbedLinks, _ string, err error) { s.space.Texts.SetError("PutVersion", err) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStubbedLinks(t)
			made := s.create(t, "https://example.com/a")
			fail(s, made.Key, boom)

			if err := s.FetchText(t.Context(), made); !errors.Is(err, boom) {
				t.Errorf("FetchText = %v, want %v", err, boom)
			}
			if puts := s.space.Texts.ListPuts(); len(puts) != 0 {
				t.Errorf("the failed fetch put %+v", puts)
			}
			if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].FailureReason != "error.notDownloaded" {
				t.Errorf("the tasks are %+v, want one that failed", tasks)
			}

			fail(s, made.Key, nil)
			if err := s.FetchText(t.Context(), made); err != nil {
				t.Errorf("the next FetchText = %v", err)
			}
		})
	}
}

func TestStartTextFetchReturnsWhileTheFetchRuns(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/story")
	if info, err := s.GetTextInfo(t.Context(), made); err != nil || info != (TextInfo{}) {
		t.Errorf("GetTextInfo before the fetch = %+v, %v", info, err)
	}
	if article, err := s.ReadArticle(t.Context(), made); err != nil || article != "" {
		t.Errorf("ReadArticle before the fetch = %q, %v", article, err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	s.fetcher.onText = func(context.Context) (fetch.Text, error) {
		close(started)
		<-release
		return fetch.Text{Producer: "article", Title: "Story", Prose: "Once upon a time"}, nil
	}

	if err := s.StartTextFetch(t.Context(), made); err != nil {
		t.Fatal(err)
	}

	id := getTaskID("text", "Mills", made.Path)
	if tasks := s.queue.ListTasks(); len(tasks) != 1 || tasks[0].ID != id {
		t.Errorf("the tasks are %+v, want %s", tasks, id)
	}
	<-started
	if err := s.StartTextFetch(t.Context(), made); !errors.Is(err, ErrBeingFetched) {
		t.Errorf("a second StartTextFetch = %v, want ErrBeingFetched", err)
	}
	if err := s.FetchText(t.Context(), made); !errors.Is(err, ErrBeingFetched) {
		t.Errorf("FetchText while another run fetches = %v, want ErrBeingFetched", err)
	}
	close(release)
	s.queue.WaitForEnd(t, id)
	if tasks := s.queue.ListTasks(); len(tasks) != 0 {
		t.Errorf("the tasks %+v are shown after the fetch ended", tasks)
	}
	if info, err := s.GetTextInfo(t.Context(), made); err != nil || info != (TextInfo{Title: "Story", Producer: "article"}) {
		t.Errorf("GetTextInfo = %+v, %v", info, err)
	}
	if article, err := s.ReadArticle(t.Context(), made); err != nil || article != "Once upon a time" {
		t.Errorf("ReadArticle = %q, %v", article, err)
	}
}

func TestReadingTheTextReturnsTheErrorOfTheHost(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	if err := s.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("the host is away")

	s.space.Folder.SetError("Read "+made.Key+recordExt, boom)
	if _, err := s.GetTextInfo(t.Context(), made); !errors.Is(err, boom) {
		t.Errorf("GetTextInfo = %v, want %v", err, boom)
	}
	for _, call := range []string{"ListVersions", "ReadText"} {
		s.space.Texts.SetError(call, boom)
		if article, err := s.ReadArticle(t.Context(), made); !errors.Is(err, boom) || article != "" {
			t.Errorf("ReadArticle with %s failing = %q, %v, want %v", call, article, err, boom)
		}
		s.space.Texts.SetError(call, nil)
	}
}

func TestConfigureFetchesEveryMissingTextOnceTheSettingIsTurnedOn(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/auto")
	s.space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{IsReset: true, Next: host.FileChangeCursor{FeedID: "feed", Seq: 8}})
	s.writeFile(t, CursorFile, `{"feedId":"feed","seq":7}`)

	s.Configure(t.Context(), func() {})
	s.Configure(t.Context(), func() { s.setSettings(fetch.Settings{IsTextDownloadAutomatic: true}) })
	s.queue.WaitForEnd(t, getTaskID("text", made.Vault, made.Path))
	s.Close()

	if puts := s.space.Texts.ListPuts(); len(puts) != 1 || puts[0].Path != made.Path {
		t.Errorf("the versions put are %+v, want one of %s", puts, made.Path)
	}
}

func TestStartFetchCopiesTheVideoOfACopyableAddress(t *testing.T) {
	for name, one := range map[string]struct {
		canCopy   bool
		downloads int32
	}{"an address with a video": {true, 1}, "an address nothing copies": {false, 0}} {
		t.Run(name, func(t *testing.T) {
			s := newStubbedLinks(t)
			made := s.create(t, "https://example.com/a")
			s.fetcher.canCopy = one.canCopy

			s.StartFetch(t.Context(), made)
			s.wg.Wait()

			if s.fetcher.downloads.Load() != one.downloads || len(s.space.Texts.ListPuts()) != 1 {
				t.Errorf("%d downloads and the versions %+v, want %d and one", s.fetcher.downloads.Load(), s.space.Texts.ListPuts(), one.downloads)
			}
			if failures := s.takeFailures(); len(failures) != 0 {
				t.Errorf("reported %q", failures)
			}
		})
	}
}
