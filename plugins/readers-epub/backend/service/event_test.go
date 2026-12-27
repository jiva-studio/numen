package service

import (
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/readers-epub/backend/usecase/texts"
)

func newFollowedBook(t *testing.T) (*testsupport.Space, *texts.Follower) {
	t.Helper()
	space, writer := newTextSpace(t)
	space.Feed.SetPage(host.FileChangeCursor{}, host.FileChangePage{
		Changes: []host.FileChange{{SourceID: 1, Path: "books/book.epub", Event: host.EventFileAdded, Seq: 1}},
		Next:    host.FileChangeCursor{FeedID: "feed", Seq: 1},
	})
	follower := texts.NewFollower(writer, func(domain.VaultID) texts.Feed {
		return texts.Feed{Changes: space.Feed, Store: space.Folder}
	}, func(what string, err error) { t.Errorf("%s: %v", what, err) })
	t.Cleanup(follower.Close)
	return space, follower
}

func TestAFilesChangedEventWritesTheTextsTheFeedNames(t *testing.T) {
	space, follower := newFollowedBook(t)
	app := &App{follower: follower}

	if err := app.HandleEvent(t.Context(), "onIndexChanged:vault"); err != nil {
		t.Fatal(err)
	}
	follower.Wait()
	if paths := listPutPaths(space); len(paths) != 0 {
		t.Fatalf("an onIndexChanged event made the texts of %q", paths)
	}

	if err := app.HandleEvent(t.Context(), "onFilesChanged:vault"); err != nil {
		t.Fatal(err)
	}
	follower.Wait()
	if paths := listPutPaths(space); !slices.Equal(paths, []string{"books/book.epub"}) {
		t.Errorf("the versions are of %q, want one of books/book.epub", paths)
	}
}

func TestAStartedPluginFollowsTheFeedOfTheShownVault(t *testing.T) {
	space, follower := newFollowedBook(t)
	s := server.New()
	followShownVault(s, space.Vault.GetVault, follower)
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()

	deadline := time.After(10 * time.Second)
	for {
		follower.Wait()
		if paths := listPutPaths(space); slices.Equal(paths, []string{"books/book.epub"}) {
			return
		}
		select {
		case <-deadline:
			t.Error("the started plugin made no text of books/book.epub")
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
