package theme_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	themeusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/theme"
)

// folderEvents is a watch of the user's themes folder whose changes a test sends.
type folderEvents struct{ changed chan []string }

func (f folderEvents) WatchOwnThemes(context.Context, time.Duration) (<-chan []string, error) {
	return f.changed, nil
}

// runWatch starts the watch of the themes and returns the channel its result arrives on.
func runWatch(ctx context.Context, plugins *fakePlugins, folder folderEvents, signals chan struct{}, send func([]string) error) <-chan error {
	subscribe := func() (<-chan struct{}, func()) { return signals, func() {} }
	result := make(chan error, 1)
	go func() {
		result <- themeusecase.NewWatchThemes(themeusecase.Sources{Plugins: plugins}, folder, 0, subscribe).Execute(ctx, send)
	}()
	synctest.Wait()
	return result
}

func getResult(result <-chan error) (bool, error) {
	select {
	case err := <-result:
		return true, err
	default:
		return false, nil
	}
}

func TestWatchThemesReturnsTheErrorOfASendOfAFolderChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		plugins := createFakePlugins()
		folder := folderEvents{changed: make(chan []string)}
		closedWindow := errors.New("the window is closed")
		result := runWatch(t.Context(), plugins, folder, make(chan struct{}), func([]string) error { return closedWindow })

		folder.changed <- []string{"nord"}
		synctest.Wait()

		if hasEnded, err := getResult(result); !hasEnded || !errors.Is(err, closedWindow) {
			t.Fatalf("watch ended %v with %v, want %v", hasEnded, err, closedWindow)
		}
	})
}

func TestWatchThemesEndsWhenTheFolderWatchCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		plugins := createFakePlugins()
		folder := folderEvents{changed: make(chan []string)}
		result := runWatch(t.Context(), plugins, folder, make(chan struct{}), func([]string) error {
			return errors.New("a change was sent after the folder watch closed")
		})

		close(folder.changed)
		synctest.Wait()

		if hasEnded, err := getResult(result); !hasEnded || err != nil {
			t.Fatalf("watch ended %v with %v, want it ended without an error", hasEnded, err)
		}
	})
}

func TestWatchThemesReportsPluginChangesUntilASendFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		plugins := createFakePlugins()
		signals := make(chan struct{})
		closedWindow := errors.New("the window is closed")
		sends := 0
		result := runWatch(t.Context(), plugins, folderEvents{changed: make(chan []string)}, signals, func([]string) error {
			sends++
			if sends > 1 {
				return closedWindow
			}
			return nil
		})

		plugins.disable()
		signals <- struct{}{}
		synctest.Wait()
		if hasEnded, err := getResult(result); hasEnded {
			t.Fatalf("the watch ended with %v after a plugin change it sent", err)
		}

		plugins.enable(createFakePlugins().themes...)
		signals <- struct{}{}
		synctest.Wait()
		if hasEnded, err := getResult(result); !hasEnded || !errors.Is(err, closedWindow) {
			t.Fatalf("watch ended %v with %v, want %v", hasEnded, err, closedWindow)
		}
	})
}

// brokenFolder is a themes folder whose watch cannot start.
type brokenFolder struct{ err error }

func (b brokenFolder) WatchOwnThemes(context.Context, time.Duration) (<-chan []string, error) {
	return nil, b.err
}

func TestWatchThemesReturnsWhyTheFolderWatchCannotStart(t *testing.T) {
	tooManyWatches := errors.New("too many open watches")
	watch := themeusecase.NewWatchThemes(themeusecase.Sources{Plugins: createFakePlugins()}, brokenFolder{err: tooManyWatches}, 0, nil)

	err := watch.Execute(t.Context(), func([]string) error { return nil })

	if !errors.Is(err, themeusecase.ErrWatchUnavailable) || !errors.Is(err, tooManyWatches) {
		t.Fatalf("Execute() = %v, want %v and %v", err, themeusecase.ErrWatchUnavailable, tooManyWatches)
	}
}

func TestWatchThemesSendsTheNamesOfTheChangedOwnThemes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		folder := folderEvents{changed: make(chan []string)}
		sent := make(chan []string, 1)
		result := runWatch(t.Context(), createFakePlugins(), folder, make(chan struct{}), func(names []string) error {
			sent <- names
			return nil
		})

		folder.changed <- []string{"nord", "paper"}
		synctest.Wait()

		if names := <-sent; !slices.Equal(names, []string{"mine:nord", "mine:paper"}) {
			t.Fatalf("sent %q, want mine:nord and mine:paper", names)
		}
		close(folder.changed)
		synctest.Wait()
		if hasEnded, err := getResult(result); !hasEnded || err != nil {
			t.Fatalf("watch ended %v with %v, want it ended without an error", hasEnded, err)
		}
	})
}
