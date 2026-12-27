package feed_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/usecase/feed"
)

type failingStore struct {
	*hosttest.Store
	readErr  error
	writeErr error
}

func (s *failingStore) Read(ctx context.Context, name string) ([]byte, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return s.Store.Read(ctx, name)
}

func (s *failingStore) Write(ctx context.Context, name string, data []byte) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	return s.Store.Write(ctx, name, data)
}

type scriptFeed struct {
	mu    sync.Mutex
	calls int
	pages []host.FileChangePage
	errs  []error
}

func (f *scriptFeed) ListFileChanges(_ context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	idx := f.calls
	f.calls++
	if idx < len(f.errs) && f.errs[idx] != nil {
		return host.FileChangePage{}, f.errs[idx]
	}
	if idx < len(f.pages) {
		return f.pages[idx], nil
	}
	return host.FileChangePage{}, nil
}

func (f *scriptFeed) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	return domain.FileStat{Path: path}, nil
}

type failingIsRunning struct {
	*recordedRuns
	isRunningErr error
}

func (f *failingIsRunning) IsRunning(ctx context.Context, vault domain.VaultID, path string) (bool, error) {
	if f.isRunningErr != nil {
		return false, f.isRunningErr
	}
	return f.recordedRuns.IsRunning(ctx, vault, path)
}

type notifyingRuns struct {
	*recordedRuns
	startedCh chan string
}

func (n *notifyingRuns) Start(ctx context.Context, vault domain.VaultID, path string) (feed.State, error) {
	state, err := n.recordedRuns.Start(ctx, vault, path)
	if err == nil && state == feed.StateStarted {
		n.startedCh <- path
	}
	return state, err
}

func TestAutomaticHandleEventAndUpdateSettings(t *testing.T) {
	s := newScene(t, "books/scan.pdf")
	runs := &notifyingRuns{recordedRuns: newRuns(), startedCh: make(chan string, 4)}
	s.follower = feed.New(
		func(domain.VaultID) feed.Vault {
			return feed.Vault{Feed: s.feed, Store: s.store, Pending: pendingjson.Codec{}}
		},
		runs,
		func(_ string, err error) { s.reported = append(s.reported, err) },
	)
	auto := feed.NewAutomatic(
		s.follower,
		func(context.Context) (domain.VaultID, error) {
			return "Physics", nil
		},
		func(_ string, err error) { s.reported = append(s.reported, err) },
	)

	// Non-files-changed event and event while off are ignored.
	if err := auto.HandleEvent(t.Context(), "onVaultOpened"); err != nil {
		t.Fatal(err)
	}
	if err := auto.HandleEvent(t.Context(), "onFilesChanged:Physics"); err != nil {
		t.Fatal(err)
	}
	if got := runs.getStartedPaths(); len(got) != 0 {
		t.Fatalf("started while off = %v, want empty", got)
	}

	// Updating to false when already false is a no-op.
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "false"})

	// Turning on triggers background run on shown vault.
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	if got := <-runs.startedCh; got != "books/scan.pdf" {
		t.Fatalf("first started path = %q, want books/scan.pdf", got)
	}
	// Calling UpdateSettings again while already on is a no-op.
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})

	auto.Close()
	if got := runs.getStartedPaths(); !slices.Equal(got, []string{"books/scan.pdf"}) {
		t.Fatalf("started after turning on = %v, want [books/scan.pdf]", got)
	}

	// New instance to test HandleEvent while on.
	s2 := newScene(t)
	auto2 := feed.NewAutomatic(
		s2.follower,
		func(context.Context) (domain.VaultID, error) { return "", errors.New("no shown vault") },
		func(_ string, err error) { s2.reported = append(s2.reported, err) },
	)
	auto2.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	s2.vault.WriteFile("books/new.pdf", "pdf bytes")
	if err := auto2.HandleEvent(t.Context(), "onFilesChanged:Physics"); err != nil {
		t.Fatal(err)
	}
	auto2.Close()
	if got := s2.runs.getStartedPaths(); !slices.Equal(got, []string{"books/new.pdf"}) {
		t.Fatalf("started on HandleEvent = %v, want [books/new.pdf]", got)
	}
}

func TestAutomaticReportsBackgroundErrorAndCancelsOnClose(t *testing.T) {
	t.Run("reports execute error", func(t *testing.T) {
		v := hosttest.New("Physics")
		readBoom := errors.New("store unreadable")
		reported := make(chan error, 1)
		follower := feed.New(
			func(domain.VaultID) feed.Vault {
				return feed.Vault{Feed: v, Store: &failingStore{Store: v.Store(), readErr: readBoom}, Pending: pendingjson.Codec{}}
			},
			newRuns(),
			func(string, error) {},
		)
		auto := feed.NewAutomatic(
			follower,
			func(context.Context) (domain.VaultID, error) { return "Physics", nil },
			func(_ string, err error) { reported <- err },
		)
		defer auto.Close()

		auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
		got := <-reported
		if !errors.Is(got, readBoom) {
			t.Fatalf("reported error = %v, want %v", got, readBoom)
		}
	})

	t.Run("close cancels in-flight getShownVault", func(t *testing.T) {
		s := newScene(t)
		entered := make(chan struct{})
		canceled := make(chan struct{})
		auto := feed.NewAutomatic(
			s.follower,
			func(ctx context.Context) (domain.VaultID, error) {
				close(entered)
				<-ctx.Done()
				close(canceled)
				return "", ctx.Err()
			},
			func(string, error) {},
		)
		auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
		<-entered
		auto.Close()
		<-canceled
	})
}

func TestFollowerErrorPathsAndResetWalk(t *testing.T) {
	t.Run("store read and forget errors in load", func(t *testing.T) {
		v := hosttest.New("Physics")
		readBoom := errors.New("read failed")
		f := feed.New(
			func(domain.VaultID) feed.Vault {
				return feed.Vault{Feed: v, Store: &failingStore{Store: v.Store(), readErr: readBoom}, Pending: pendingjson.Codec{}}
			},
			newRuns(),
			func(string, error) {},
		)
		if err := f.Execute(t.Context(), "Physics"); !errors.Is(err, readBoom) {
			t.Fatalf("Execute on read error = %v, want %v", err, readBoom)
		}

		forgetBoom := errors.New("write cursor failed")
		f2 := feed.New(
			func(domain.VaultID) feed.Vault {
				return feed.Vault{Feed: v, Store: &failingStore{Store: v.Store(), writeErr: forgetBoom}, Pending: pendingjson.Codec{}}
			},
			newRuns(),
			func(string, error) {},
		)
		if err := f2.Execute(t.Context(), "Physics"); !errors.Is(err, forgetBoom) {
			t.Fatalf("Execute on forget error = %v, want %v", err, forgetBoom)
		}
	})

	t.Run("review head error, walk error, and mid-walk reset", func(t *testing.T) {
		headBoom := errors.New("head failed")
		v := hosttest.New("Physics")
		sf := &scriptFeed{
			// First call is Follow's ListFileChanges (reset triggers review), second is review's head query.
			pages: []host.FileChangePage{{IsReset: true}},
			errs:  []error{nil, headBoom},
		}
		f := feed.New(
			func(domain.VaultID) feed.Vault {
				return feed.Vault{Feed: sf, Store: v.Store(), Pending: pendingjson.Codec{}}
			},
			newRuns(),
			func(string, error) {},
		)
		if err := f.Execute(t.Context(), "Physics"); !errors.Is(err, headBoom) {
			t.Fatalf("Execute on review head error = %v, want %v", err, headBoom)
		}

		walkBoom := errors.New("walk failed")
		v2 := hosttest.New("Physics")
		sf2 := &scriptFeed{
			pages: []host.FileChangePage{
				{IsReset: true},
				{Next: host.FileChangeCursor{FeedID: "f1", Seq: 5}},
			},
			errs: []error{nil, nil, walkBoom},
		}
		f2 := feed.New(
			func(domain.VaultID) feed.Vault {
				return feed.Vault{Feed: sf2, Store: v2.Store(), Pending: pendingjson.Codec{}}
			},
			newRuns(),
			func(string, error) {},
		)
		if err := f2.Execute(t.Context(), "Physics"); !errors.Is(err, walkBoom) {
			t.Fatalf("Execute on review walk error = %v, want %v", err, walkBoom)
		}

		// Mid-walk reset reports error and stops walking.
		v3 := hosttest.New("Physics")
		var reported []error
		sf3 := &scriptFeed{
			pages: []host.FileChangePage{
				{IsReset: true},
				{Next: host.FileChangeCursor{FeedID: "f1", Seq: 5}},
				{IsReset: true},
			},
		}
		f3 := feed.New(
			func(domain.VaultID) feed.Vault {
				return feed.Vault{Feed: sf3, Store: v3.Store(), Pending: pendingjson.Codec{}}
			},
			newRuns(),
			func(_ string, err error) { reported = append(reported, err) },
		)
		if err := f3.Execute(t.Context(), "Physics"); err != nil {
			t.Fatalf("Execute on mid-walk reset = %v, want nil", err)
		}
		if len(reported) != 1 {
			t.Fatalf("reported count = %d, want 1", len(reported))
		}
	})

	t.Run("writePendingFiles error and IsRunning error", func(t *testing.T) {
		v := hosttest.New("Physics")
		v.WriteFile("books/scan.pdf", "pdf bytes")
		writeBoom := errors.New("disk full")
		f := feed.New(
			func(domain.VaultID) feed.Vault {
				return feed.Vault{Feed: v, Store: &failingStore{Store: v.Store(), writeErr: writeBoom}, Pending: pendingjson.Codec{}}
			},
			newRuns(),
			func(string, error) {},
		)
		if err := f.Execute(t.Context(), "Physics"); !errors.Is(err, writeBoom) {
			t.Fatalf("Execute on write error = %v, want %v", err, writeBoom)
		}

		v2 := hosttest.New("Physics")
		v2.WriteFile("books/scan.pdf", "pdf bytes")
		runs := &failingIsRunning{recordedRuns: newRuns()}
		f2 := feed.New(
			func(domain.VaultID) feed.Vault {
				return feed.Vault{Feed: v2, Store: v2.Store(), Pending: pendingjson.Codec{}}
			},
			runs,
			func(string, error) {},
		)
		if err := f2.Execute(t.Context(), "Physics"); err != nil {
			t.Fatal(err)
		}
		runs.isRunningErr = errors.New("status unavailable")
		if err := f2.Execute(t.Context(), "Physics"); !errors.Is(err, runs.isRunningErr) {
			t.Fatalf("Execute on IsRunning error = %v, want %v", err, runs.isRunningErr)
		}
	})
}

func TestTheEndOfARunStartsTheChangedScanOnlyWhileTheSettingIsOn(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	auto := feed.NewAutomatic(
		s.follower,
		func(context.Context) (domain.VaultID, error) { return "", errors.New("no vault") },
		func(what string, err error) { t.Errorf("%s: %v", what, err) },
	)
	s.update(t)
	s.vault.WriteFile("books/ohm.pdf", "the second edition")
	s.update(t)
	s.runs.finish("books/ohm.pdf", false)

	auto.HandleRunEnd(t.Context(), "Physics", "books/ohm.pdf")
	s.checkStartedPaths(t, "books/ohm.pdf")

	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	auto.HandleRunEnd(t.Context(), "Physics", "books/ohm.pdf")
	s.checkStartedPaths(t, "books/ohm.pdf", "books/ohm.pdf")

	s.vault.WriteFile("books/ohm.pdf", "the third edition")
	s.update(t)
	s.runs.finish("books/ohm.pdf", false)
	auto.Close()
	auto.HandleRunEnd(t.Context(), "Physics", "books/ohm.pdf")
	s.checkStartedPaths(t, "books/ohm.pdf", "books/ohm.pdf")
}

func TestAFailedUpdateAtTheEndOfARunIsReported(t *testing.T) {
	s := newScene(t, "books/ohm.pdf")
	var reported []error
	auto := feed.NewAutomatic(
		s.follower,
		func(context.Context) (domain.VaultID, error) { return "", errors.New("no vault") },
		func(_ string, err error) { reported = append(reported, err) },
	)
	defer auto.Close()
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	s.update(t)
	s.vault.WriteFile("books/ohm.pdf", "the second edition")
	s.update(t)
	s.runs.finish("books/ohm.pdf", true)
	diskFull := errors.New("disk full")
	s.store.Refuse(feed.PendingFile, diskFull)

	auto.HandleRunEnd(t.Context(), "Physics", "books/ohm.pdf")

	if len(reported) != 1 || !errors.Is(reported[0], diskFull) {
		t.Errorf("reported %v, want %v", reported, diskFull)
	}
}
