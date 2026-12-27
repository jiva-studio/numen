package service

import (
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/extract"
)

func newFollowedSpace(t *testing.T) (*testsupport.Space, *testsupport.TextRequests, *extract.Follower) {
	t.Helper()
	space, writer := testsupport.NewSpace("vault"), testsupport.NewTextRequests()
	end := host.FileChangeCursor{FeedID: "feed", Seq: 1}
	space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: "books/tiny.pdf", Event: host.EventFileAdded, Seq: 1}}, Next: end,
	})
	follower := testsupport.NewFollower(t, testsupport.NewSpaces(space), writer, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	return space, writer, follower
}

func getTinyRequests() []extract.Request {
	return []extract.Request{{Vault: "vault", Path: "books/tiny.pdf"}}
}

func TestAFilesChangedEventWritesTheTextLayersTheFeedNames(t *testing.T) {
	_, writer, follower := newFollowedSpace(t)
	app := &App{follower: follower}

	if err := app.HandleEvent(t.Context(), "onIndexChanged:vault"); err != nil {
		t.Fatal(err)
	}
	follower.Wait()
	if got := writer.TakeRequests(); len(got) != 0 {
		t.Fatalf("an onIndexChanged event asked for the text layers %+v", got)
	}

	if err := app.HandleEvent(t.Context(), "onFilesChanged:vault"); err != nil {
		t.Fatal(err)
	}
	follower.Wait()
	if got := writer.TakeRequests(); !slices.Equal(got, getTinyRequests()) {
		t.Errorf("the text layers asked for are %+v, want %+v", got, getTinyRequests())
	}
}

func TestAStartedPluginFollowsTheFeedOfTheShownVault(t *testing.T) {
	space, writer, follower := newFollowedSpace(t)
	s := server.New()
	followShownVault(s, space.Vault, follower)
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()

	deadline := time.After(10 * time.Second)
	for {
		follower.Wait()
		if got := writer.TakeRequests(); slices.Equal(got, getTinyRequests()) {
			return
		}
		select {
		case <-deadline:
			t.Error("the started plugin asked for no text layer of books/tiny.pdf")
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestAnEventBeforeTheStartOfThePluginIsIgnored(t *testing.T) {
	if err := NewApp().HandleEvent(t.Context(), "onFilesChanged:vault"); err != nil {
		t.Errorf("HandleEvent = %v, want no error", err)
	}
}
