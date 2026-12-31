package link

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"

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
	s.space.Texts.SetError("ListVersions", boom)
	if has, err := s.hasText(t.Context(), made); has || !errors.Is(err, boom) {
		t.Errorf("hasText = %v, %v, want false and the list error", has, err)
	}
}

func TestReadArticleSelectsTheLiveVersion(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	other := made
	other.Key = "previous"
	s.fetcher.text.Prose = "old text"
	if err := s.FetchText(t.Context(), other); err != nil {
		t.Fatal(err)
	}
	s.fetcher.text.Prose = "current text"
	if err := s.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	if article, err := s.ReadArticle(t.Context(), made); err != nil || article != "current text" {
		t.Errorf("ReadArticle = %q, %v, want the current text", article, err)
	}
}

func TestStartFetchReportsTheCopyFailure(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	s.fetcher.copyErr = errors.New("connection lost")
	s.StartFetch(t.Context(), made)
	s.wg.Wait()
	if failures := s.takeFailures(); !slices.Equal(failures, []string{"copy the video of " + made.Path}) {
		t.Errorf("reported %v, want the copy failure", failures)
	}
}

func TestImportURLReportsMissingTextMetadata(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	if err := s.FetchText(t.Context(), made); err != nil {
		t.Fatal(err)
	}
	s.fetcher.textErr = fetch.ErrNothingDownloaded
	s.space.Folder.SetError("Read "+made.Key+recordExt, errors.New("the record is unreadable"))
	out, err := s.ImportURL(t.Context(), ImportRequest{URL: made.URL})
	if err != nil || out.Error != "the record is unreadable" || out.HasText {
		t.Errorf("ImportURL = %+v, %v, want the record error", out, err)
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

func TestConfigureReviewsOnlyWhenAutomaticDownloadIsTurnedOn(t *testing.T) {
	s := newStubbedLinks(t)
	s.writeFile(t, CursorFile, `{"feedId":"feed","seq":7}`)
	s.Configure(t.Context(), func() { s.setSettings(fetch.Settings{IsTextDownloadAutomatic: true}) })
	s.wg.Wait()
	s.Configure(t.Context(), func() {})
	s.wg.Wait()
	queries := s.space.Feed.ListQueries()
	want := host.FileChangeCursor{FeedID: "feed", Seq: 7}
	if len(queries) != 2 || queries[0].Since != want || queries[1].Since != want {
		t.Errorf("queries = %+v, want both to keep the cursor", queries)
	}
}

func TestMissingTextFetchReportsAVaultFailure(t *testing.T) {
	s := newStubbedLinks(t)
	s.setSettings(fetch.Settings{IsTextDownloadAutomatic: true})
	failure := errors.New("vault unavailable")
	s.space.Vault.SetError("GetVault", failure)
	if err := s.FetchMissingTexts(t.Context()); !errors.Is(err, failure) {
		t.Errorf("FetchMissingTexts = %v, want the vault failure", err)
	}
	s.StartMissingTextFetch(t.Context(), false)
	s.wg.Wait()
	if failures := s.takeFailures(); !slices.Equal(failures, []string{"download the missing texts of the links"}) {
		t.Errorf("reported %v, want one vault error", failures)
	}
}

type recordedBackground struct {
	run     func(context.Context)
	reports int
}

func (b *recordedBackground) start(_ context.Context, run func(context.Context))         { b.run = run }
func (b *recordedBackground) reportError(string, error)                                  { b.reports++ }
func (b *recordedBackground) reportBackgroundError(context.Context, string, Link, error) { b.reports++ }

func TestMissingTextFetchReportsOnlyActiveFailures(t *testing.T) {
	s := newStubbedLinks(t)
	s.setSettings(fetch.Settings{IsTextDownloadAutomatic: true})
	work := &recordedBackground{}
	s.MissingTexts.work = work
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	s.StartMissingTextFetch(t.Context(), false)
	work.run(t.Context())
	s.StartMissingTextFetch(t.Context(), false)
	work.run(canceled)
	if work.reports != 0 {
		t.Errorf("reported %d failures for a successful and canceled pass", work.reports)
	}
	made := s.create(t, "https://example.com/a")
	if err := s.fetchMissingText(t.Context(), s.space.Vault, made.Path); err != nil || work.reports != 0 {
		t.Errorf("successful fetch = %v, reports = %d", err, work.reports)
	}
	s.space.Texts.RemoveVersions(made.Path)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	s.fetcher.onText = func(context.Context) (fetch.Text, error) {
		stop()
		return fetch.Text{}, errors.New("failed during cancellation")
	}
	if err := s.fetchMissingText(ctx, s.space.Vault, made.Path); !errors.Is(err, context.Canceled) || work.reports != 0 {
		t.Errorf("canceled fetch = %v, reports = %d", err, work.reports)
	}
}

func TestMissingTextFetchCoalescesWakesAndKeepsTheReview(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStubbedLinks(t)
		s.setSettings(fetch.Settings{IsTextDownloadAutomatic: true})
		s.space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{IsReset: true, Next: host.FileChangeCursor{FeedID: "feed", Seq: 7}})
		made := s.create(t, "https://example.com/a")
		release := make(chan struct{})
		s.fetcher.onText = func(context.Context) (fetch.Text, error) {
			<-release
			return fetch.Text{Prose: "text"}, nil
		}
		s.StartMissingTextFetch(t.Context(), false)
		synctest.Wait()
		s.StartMissingTextFetch(t.Context(), true)
		s.StartMissingTextFetch(t.Context(), false)
		synctest.Wait()
		if queries := s.space.Feed.ListQueries(); len(queries) != 1 {
			t.Errorf("queries during the first pass = %v, want one", queries)
		}
		close(release)
		s.wg.Wait()
		s.StartMissingTextFetch(t.Context(), false)
		s.wg.Wait()
		queries := s.space.Feed.ListQueries()
		if len(queries) != 5 || queries[2].Since != (host.FileChangeCursor{}) || queries[4].Since.Seq != 7 {
			t.Errorf("queries = %v, want the first pass, one review and a normal pass", queries)
		}
		if puts := s.space.Texts.ListPuts(); len(puts) != 1 || puts[0].Path != made.Path {
			t.Errorf("saved texts = %+v, want one", puts)
		}
		if failures := s.takeFailures(); len(failures) != 0 {
			t.Errorf("reported %v, want no failures", failures)
		}
	})
}

func TestMissingTextsReportsTheFailedFetchOnceAndContinues(t *testing.T) {
	s := newStubbedLinks(t)
	first := s.create(t, "https://example.com/first")
	second := s.create(t, "https://example.com/second")
	s.fetcher.textErr = errors.New("the site is away")
	if err := s.fetchMissingTextsAt(t.Context(), s.space.Vault, []string{"", first.Path, first.Path, second.Path}); err != nil {
		t.Fatal(err)
	}
	if got, want := s.takeFailures(), []string{"fetch the text of " + first.Path, "fetch the text of " + second.Path}; !slices.Equal(got, want) {
		t.Errorf("reported %v, want %v", got, want)
	}
}

func TestMissingTextsReportsAReviewError(t *testing.T) {
	s := newStubbedLinks(t)
	s.setSettings(fetch.Settings{IsTextDownloadAutomatic: true})
	s.space.Folder.SetError("Write "+CursorFile, errors.New("the disk is full"))
	s.StartMissingTextFetch(t.Context(), true)
	s.wg.Wait()
	if got := s.takeFailures(); !slices.Equal(got, []string{"download the missing texts of the links"}) {
		t.Errorf("reported %v, want a review failure", got)
	}
	if queries := s.space.Feed.ListQueries(); len(queries) != 0 {
		t.Errorf("review followed the feed after a failed cursor reset: %v", queries)
	}
}

func TestMissingTextsStopsWhenTheFetchIsCanceled(t *testing.T) {
	s := newStubbedLinks(t)
	made := s.create(t, "https://example.com/a")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.fetcher.onText = func(context.Context) (fetch.Text, error) {
		cancel()
		return fetch.Text{}, context.Canceled
	}
	if err := s.fetchMissingText(ctx, s.space.Vault, made.Path); !errors.Is(err, context.Canceled) {
		t.Errorf("fetchMissingText = %v, want cancellation", err)
	}
	if failures := s.takeFailures(); len(failures) != 0 {
		t.Errorf("reported %v after cancellation", failures)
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
