package feed_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/changes"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/pendingjson"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/feed"
)

func TestAutomaticHandleEventAndSettings(t *testing.T) {
	s := newScene(t, "lectures/first.mp3")
	var mu sync.Mutex
	var reports []error
	shownCh := make(chan struct{}, 2)
	auto := feed.NewAutomatic(
		s.follower,
		func(_ context.Context) (domain.VaultID, error) {
			shownCh <- struct{}{}
			return s.vault.Vault().ID, nil
		},
		func(_ string, err error) {
			mu.Lock()
			reports = append(reports, err)
			mu.Unlock()
		},
	)
	defer auto.Close()

	// Unrelated event and event while off do nothing.
	if err := auto.HandleEvent(t.Context(), "onSomethingElse"); err != nil {
		t.Fatal(err)
	}
	if err := auto.HandleEvent(t.Context(), "onFilesChanged:"+string(s.vault.Vault().ID)); err != nil {
		t.Fatal(err)
	}
	if got := s.runs.getStartedPaths(); len(got) != 0 {
		t.Fatalf("started while off = %v, want empty", got)
	}

	// Setting off when already off does nothing.
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "false"})

	// Turning on runs background follow on shown vault.
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	<-shownCh

	// Calling UpdateSettings with true again while already on does not spawn another run.
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})

	// Add another recording and trigger HandleEvent while on.
	s.vault.WriteFile("lectures/second.mp3", "more bytes")
	if err := auto.HandleEvent(t.Context(), "onFilesChanged:"+string(s.vault.Vault().ID)); err != nil {
		t.Fatal(err)
	}
	started := s.runs.getStartedPaths()
	if len(started) < 1 {
		t.Fatalf("expected recordings to start, got %v", started)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(reports) != 0 {
		t.Errorf("unexpected reports: %v", reports)
	}
}

func TestAutomaticUpdateSettingsErrorsAndClose(t *testing.T) {
	// getShownVault error is ignored without reporting.
	s1 := newScene(t)
	reportedCh := make(chan error, 1)
	auto1 := feed.NewAutomatic(
		s1.follower,
		func(_ context.Context) (domain.VaultID, error) {
			return "", errors.New("no vault")
		},
		func(_ string, err error) { reportedCh <- err },
	)
	auto1.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	auto1.Close()
	select {
	case err := <-reportedCh:
		t.Fatalf("unexpected report on getShownVault error: %v", err)
	default:
	}

	// Follower failure is reported.
	errStore := errors.New("store read failed")
	failFollower := feed.New(
		func(domain.VaultID) feed.Vault {
			return feed.Vault{Feed: s1.feed, Store: erringStore{readErr: errStore}, Pending: pendingjson.Codec{}}
		},
		newRuns(),
		func(_ string, _ error) {},
	)
	auto2 := feed.NewAutomatic(
		failFollower,
		func(_ context.Context) (domain.VaultID, error) { return "v1", nil },
		func(_ string, err error) { reportedCh <- err },
	)
	auto2.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	gotErr := <-reportedCh
	auto2.Close()
	if !errors.Is(gotErr, errStore) {
		t.Errorf("reported error = %v, want %v", gotErr, errStore)
	}

	// Close cancels in-flight getShownVault context.
	entered := make(chan struct{})
	canceled := make(chan error, 1)
	auto3 := feed.NewAutomatic(
		s1.follower,
		func(ctx context.Context) (domain.VaultID, error) {
			close(entered)
			<-ctx.Done()
			canceled <- ctx.Err()
			return "", ctx.Err()
		},
		func(_ string, _ error) {},
	)
	auto3.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	<-entered
	auto3.Close()
	if err := <-canceled; !errors.Is(err, context.Canceled) {
		t.Errorf("canceled err = %v, want context.Canceled", err)
	}
}

type erringStore struct {
	readErr   error
	writeErr  error
	writeOnly string
	deleteErr error
}

func (s erringStore) Read(_ context.Context, _ string) ([]byte, error) {
	if s.readErr != nil {
		return nil, s.readErr
	}
	return nil, host.ErrNotExist
}

func (s erringStore) Write(_ context.Context, name string, _ []byte) error {
	if s.writeOnly != "" && name != s.writeOnly {
		return nil
	}
	return s.writeErr
}

func (s erringStore) Delete(_ context.Context, _ string) error {
	return s.deleteErr
}

type scriptFeed struct {
	calls int
	pages []host.FileChangePage
	errs  []error
}

func (f *scriptFeed) ListFileChanges(_ context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	i := f.calls
	f.calls++
	if i < len(f.errs) && f.errs[i] != nil {
		return host.FileChangePage{}, f.errs[i]
	}
	if i < len(f.pages) {
		return f.pages[i], nil
	}
	return host.FileChangePage{}, nil
}

type erringRuns struct {
	isRunningErr error
}

func (r erringRuns) Start(_ context.Context, _ domain.VaultID, _ string, _ func()) (feed.State, error) {
	return feed.StateStarted, nil
}

func (r erringRuns) IsRunning(_ context.Context, _ domain.VaultID, _ string) (bool, error) {
	return false, r.isRunningErr
}

func TestFeedErrorPaths(t *testing.T) {
	v := hosttest.New("Lectures")
	v.WriteFile("lectures/a.mp3", "bytes")

	// load: store.Read non-ErrNotExist error.
	errRead := errors.New("read boom")
	f := feed.New(
		func(domain.VaultID) feed.Vault {
			return feed.Vault{Feed: v, Store: erringStore{readErr: errRead}, Pending: pendingjson.Codec{}}
		},
		newRuns(),
		func(_ string, _ error) {},
	)
	if err := f.Execute(t.Context(), "v1"); !errors.Is(err, errRead) {
		t.Errorf("Execute read error = %v, want %v", err, errRead)
	}

	// load: Forget error when pending missing and cursor Write fails.
	errForget := errors.New("forget boom")
	fForget := feed.New(
		func(domain.VaultID) feed.Vault {
			return feed.Vault{Feed: v, Store: erringStore{writeErr: errForget, writeOnly: feed.CursorFile}, Pending: pendingjson.Codec{}}
		},
		newRuns(),
		func(_ string, _ error) {},
	)
	if err := fForget.Execute(t.Context(), "v1"); !errors.Is(err, errForget) {
		t.Errorf("Execute forget error = %v, want %v", err, errForget)
	}

	// review: ListFileChanges error on head read, error on page read, and IsReset during walk.
	errHead := errors.New("head boom")
	sfHead := &scriptFeed{
		pages: []host.FileChangePage{{IsReset: true}},
		errs:  []error{nil, errHead},
	}
	fHead := feed.New(
		func(domain.VaultID) feed.Vault {
			return feed.Vault{Feed: sfHead, Store: hosttest.New("A").Store(), Pending: pendingjson.Codec{}}
		},
		newRuns(),
		func(_ string, _ error) {},
	)
	if err := fHead.Execute(t.Context(), "v1"); !errors.Is(err, errHead) {
		t.Errorf("Execute review head error = %v, want %v", err, errHead)
	}

	errPage := errors.New("page boom")
	sfPage := &scriptFeed{
		pages: []host.FileChangePage{{IsReset: true}, {Next: host.FileChangeCursor{FeedID: "f1"}}},
		errs:  []error{nil, nil, errPage},
	}
	fPage := feed.New(
		func(domain.VaultID) feed.Vault {
			return feed.Vault{Feed: sfPage, Store: hosttest.New("B").Store(), Pending: pendingjson.Codec{}}
		},
		newRuns(),
		func(_ string, _ error) {},
	)
	if err := fPage.Execute(t.Context(), "v1"); !errors.Is(err, errPage) {
		t.Errorf("Execute review page error = %v, want %v", err, errPage)
	}

	sfReset := &scriptFeed{
		pages: []host.FileChangePage{
			{IsReset: true},
			{Next: host.FileChangeCursor{FeedID: "f1"}},
			{IsReset: true},
		},
	}
	fReset := feed.New(
		func(domain.VaultID) feed.Vault {
			return feed.Vault{Feed: sfReset, Store: hosttest.New("C").Store(), Pending: pendingjson.Codec{}}
		},
		newRuns(),
		func(_ string, _ error) {},
	)
	if err := fReset.Execute(t.Context(), "v1"); !errors.Is(err, changes.ErrReset) {
		t.Errorf("Execute review reset = %v, want %v", err, changes.ErrReset)
	}

	// writePendingFiles error.
	errWrite := errors.New("write boom")
	fWrite := feed.New(
		func(domain.VaultID) feed.Vault {
			return feed.Vault{Feed: v, Store: erringStore{writeErr: errWrite, writeOnly: feed.PendingFile}, Pending: pendingjson.Codec{}}
		},
		newRuns(),
		func(_ string, _ error) {},
	)
	if err := fWrite.Execute(t.Context(), "v1"); !errors.Is(err, errWrite) {
		t.Errorf("Execute write error = %v, want %v", err, errWrite)
	}

	// startPendingRuns: IsRunning error on second Execute.
	errRun := errors.New("isRunning boom")
	v2 := hosttest.New("Lectures2")
	v2.WriteFile("lectures/b.mp3", "bytes")
	fRun := feed.New(
		func(domain.VaultID) feed.Vault {
			return feed.Vault{Feed: v2, Store: v2.Store(), Pending: pendingjson.Codec{}}
		},
		erringRuns{isRunningErr: errRun},
		func(_ string, _ error) {},
	)
	if err := fRun.Execute(t.Context(), "v2"); err != nil {
		t.Fatalf("first Execute = %v", err)
	}
	if err := fRun.Execute(t.Context(), "v2"); !errors.Is(err, errRun) {
		t.Errorf("second Execute IsRunning error = %v, want %v", err, errRun)
	}
}

func TestAnotherEventDoesNothingWhileTheSettingIsOn(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	auto := feed.NewAutomatic(s.follower, func(context.Context) (domain.VaultID, error) {
		return "", errors.New("no window is open")
	}, func(string, error) {})
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})

	err := auto.HandleEvent(t.Context(), "onNoteOpened:"+string(s.vault.Vault().ID))
	auto.Close()

	if err != nil {
		t.Fatal(err)
	}
	s.checkStartedPaths(t)
}

func TestCloseWaitsForTheBackgroundRun(t *testing.T) {
	s := newScene(t)
	entered := make(chan struct{})
	var isEnded atomic.Bool
	auto := feed.NewAutomatic(s.follower, func(ctx context.Context) (domain.VaultID, error) {
		close(entered)
		<-ctx.Done()
		isEnded.Store(true)
		return "", ctx.Err()
	}, func(string, error) {})
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	<-entered

	auto.Close()

	if !isEnded.Load() {
		t.Error("Close returned before the background run ended")
	}
}

func TestNoVaultIsFollowedWhenTheHostCannotNameTheShownOne(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	var isOpened atomic.Bool
	follower := feed.New(func(domain.VaultID) feed.Vault {
		isOpened.Store(true)
		return feed.Vault{Feed: s.feed, Store: s.store, Pending: pendingjson.Codec{}}
	}, s.runs, func(string, error) {})
	asked := make(chan struct{})
	auto := feed.NewAutomatic(follower, func(context.Context) (domain.VaultID, error) {
		close(asked)
		return "", errors.New("no window is open")
	}, func(string, error) {})
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	<-asked

	auto.Close()

	if isOpened.Load() {
		t.Error("a vault was followed although the host named none")
	}
}

// heldStore is the plugin's store folder whose reads wait until they are canceled.
type heldStore struct {
	entered chan struct{}
}

func (h heldStore) Read(ctx context.Context, _ string) ([]byte, error) {
	close(h.entered)
	<-ctx.Done()
	return nil, ctx.Err()
}

func (heldStore) Write(context.Context, string, []byte) error { return nil }

func TestAFollowCanceledByTheCloseIsNotReported(t *testing.T) {
	s := newScene(t)
	entered := make(chan struct{})
	follower := feed.New(func(domain.VaultID) feed.Vault {
		return feed.Vault{Feed: s.feed, Store: heldStore{entered: entered}, Pending: pendingjson.Codec{}}
	}, s.runs, func(string, error) {})
	var reported atomic.Int32
	auto := feed.NewAutomatic(follower, func(context.Context) (domain.VaultID, error) {
		return s.vault.Vault().ID, nil
	}, func(string, error) { reported.Add(1) })
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	<-entered

	auto.Close()

	if count := reported.Load(); count != 0 {
		t.Errorf("reported %d failures, want none for a follow the close canceled", count)
	}
}

func TestTheShownVaultIsNotFollowedWhenTheSettingTurnedOffMeanwhile(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	asked, answer := make(chan struct{}), make(chan struct{})
	auto := feed.NewAutomatic(s.follower, func(context.Context) (domain.VaultID, error) {
		close(asked)
		<-answer
		return s.vault.Vault().ID, nil
	}, func(string, error) {})
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	<-asked

	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "false"})
	close(answer)
	auto.Close()

	s.checkStartedPaths(t)
}

func TestOnlyTurningTheSettingOnReadsTheShownVault(t *testing.T) {
	s := newScene(t)
	var asked atomic.Int32
	auto := feed.NewAutomatic(s.follower, func(context.Context) (domain.VaultID, error) {
		asked.Add(1)
		return "", errors.New("no window is open")
	}, func(string, error) {})

	for _, value := range []string{"true", "true", "false", "false"} {
		auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: value})
	}
	auto.Close()

	if count := asked.Load(); count != 1 {
		t.Errorf("the shown vault was read %d times, want once when the setting turned on", count)
	}
}

func TestTheEndOfARunStartsTheChangedRecordingOnlyWhileTheSettingIsOn(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	auto := feed.NewAutomatic(
		s.follower,
		func(context.Context) (domain.VaultID, error) { return "", errors.New("no vault") },
		func(what string, err error) { t.Errorf("%s: %v", what, err) },
	)
	s.update(t)
	s.vault.WriteFile("lectures/ohm.mp3", "the second edition")
	s.update(t)
	s.runs.finish("lectures/ohm.mp3", false)

	auto.HandleRunEnd(t.Context(), "Lectures", "lectures/ohm.mp3")
	s.checkStartedPaths(t, "lectures/ohm.mp3")

	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	auto.HandleRunEnd(t.Context(), "Lectures", "lectures/ohm.mp3")
	s.checkStartedPaths(t, "lectures/ohm.mp3", "lectures/ohm.mp3")

	s.vault.WriteFile("lectures/ohm.mp3", "the third edition")
	s.update(t)
	s.runs.finish("lectures/ohm.mp3", false)
	auto.Close()
	auto.HandleRunEnd(t.Context(), "Lectures", "lectures/ohm.mp3")
	s.checkStartedPaths(t, "lectures/ohm.mp3", "lectures/ohm.mp3")
}

func TestAFailedUpdateAtTheEndOfARunIsReported(t *testing.T) {
	s := newScene(t, "lectures/ohm.mp3")
	var reported []error
	auto := feed.NewAutomatic(
		s.follower,
		func(context.Context) (domain.VaultID, error) { return "", errors.New("no vault") },
		func(_ string, err error) { reported = append(reported, err) },
	)
	defer auto.Close()
	auto.UpdateSettings(t.Context(), map[string]string{feed.SettingAutomatic: "true"})
	s.update(t)
	s.vault.WriteFile("lectures/ohm.mp3", "the second edition")
	s.update(t)
	s.runs.finish("lectures/ohm.mp3", true)
	diskFull := errors.New("disk full")
	s.store.Refuse(feed.PendingFile, diskFull)

	auto.HandleRunEnd(t.Context(), "Lectures", "lectures/ohm.mp3")

	if len(reported) != 1 || !errors.Is(reported[0], diskFull) {
		t.Errorf("reported %v, want %v", reported, diskFull)
	}
}
