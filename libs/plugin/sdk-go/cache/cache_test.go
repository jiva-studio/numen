package cache_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/plugintest"
)

func TestSyncGetCachesHitsAndExpiresAfterTTL(t *testing.T) {
	now := newFakeClock(time.Unix(1000, 0))
	var calls int
	c := cache.New[[]string](
		"models",
		cache.WithTTL(10*time.Minute),
		cache.WithClock(now),
	)
	load := func(context.Context) ([]string, error) {
		calls++
		return []string{"m1", "m2"}, nil
	}

	got1, found1, err1 := c.Get(t.Context(), "k1", load)
	if err1 != nil || !found1 || !slices.Equal(got1, []string{"m1", "m2"}) || calls != 1 {
		t.Fatalf("first Get = %v, %v, %v (calls=%d)", got1, found1, err1, calls)
	}

	now.Advance(5 * time.Minute)
	got2, found2, err2 := c.Get(t.Context(), "k1", load)
	if err2 != nil || !found2 || !slices.Equal(got2, []string{"m1", "m2"}) || calls != 1 {
		t.Fatalf("second Get within TTL = %v, %v, %v (calls=%d)", got2, found2, err2, calls)
	}

	now.Advance(6 * time.Minute)
	got3, found3, err3 := c.Get(t.Context(), "k1", load)
	if err3 != nil || !found3 || !slices.Equal(got3, []string{"m1", "m2"}) || calls != 2 {
		t.Fatalf("third Get after TTL = %v, %v, %v (calls=%d)", got3, found3, err3, calls)
	}
}

func TestSyncFailureBackoffSkipsReloadUntilBackoffElapses(t *testing.T) {
	now := newFakeClock(time.Unix(2000, 0))
	var calls int
	c := cache.New[string](
		"models",
		cache.WithFailureBackoff(30*time.Second),
		cache.WithClock(now),
	)
	load := func(context.Context) (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("boom")
		}
		return "ok", nil
	}

	_, found, err := c.Get(t.Context(), "k1", load)
	if err == nil || found || !c.HasFailed("k1") || calls != 1 {
		t.Fatalf("first Get = found=%v, err=%v, failed=%v, calls=%d", found, err, c.HasFailed("k1"), calls)
	}

	now.Advance(10 * time.Second)
	_, found, err = c.Get(t.Context(), "k1", load)
	if err != nil || found || calls != 1 {
		t.Fatalf("second Get during backoff = found=%v, err=%v, calls=%d", found, err, calls)
	}

	now.Advance(25 * time.Second)
	val, found, err := c.Get(t.Context(), "k1", load)
	if err != nil || !found || val != "ok" || c.HasFailed("k1") || calls != 2 {
		t.Fatalf("third Get after backoff = %q, found=%v, err=%v, failed=%v, calls=%d", val, found, err, c.HasFailed("k1"), calls)
	}
}

func TestAsyncGet_ServesStaleWhileRevalidating(t *testing.T) {
	plugintest.GrantStorage(t)

	now := newFakeClock(time.Unix(3000, 0))

	c := cache.New[[]string](
		"models",
		cache.WithTTL(5*time.Minute),
		cache.WithBackground(cache.Spawn),
		cache.WithClock(now),
	)

	firstGate := make(chan struct{})
	firstDone := make(chan struct{})
	val, found, err := c.Get(t.Context(), "k1", func(context.Context) ([]string, error) {
		<-firstGate
		defer close(firstDone)
		return []string{"v1"}, nil
	})
	if err != nil || found || len(val) != 0 || c.HasFailed("k1") {
		t.Fatalf("initial async Get = %v, found=%v, err=%v, failed=%v", val, found, err, c.HasFailed("k1"))
	}

	close(firstGate)
	<-firstDone
	waitForCondition(t, func() bool {
		v, ok, err := c.Get(t.Context(), "k1", nil)
		if err != nil {
			t.Fatal(err)
		}
		return ok && slices.Equal(v, []string{"v1"})
	})

	now.Advance(10 * time.Minute)
	secondGate := make(chan struct{})
	stale, found, err := c.Get(t.Context(), "k1", func(context.Context) ([]string, error) {
		<-secondGate
		return []string{"v2"}, nil
	})
	if err != nil || !found || !slices.Equal(stale, []string{"v1"}) {
		t.Fatalf("stale-while-revalidate Get = %v, found=%v, err=%v", stale, found, err)
	}

	close(secondGate)
	waitForCondition(t, func() bool {
		v, ok, err := c.Get(t.Context(), "k1", nil)
		if err != nil {
			t.Fatal(err)
		}
		return ok && slices.Equal(v, []string{"v2"})
	})
}

func TestAsyncGetRecordsFailureAfterBackgroundError(t *testing.T) {
	plugintest.GrantStorage(t)

	var reported atomic.Value
	c := cache.New[[]string]("models", cache.WithBackground(cache.Spawn), cache.WithErrorHandler(func(err error) {
		reported.Store(err.Error())
	}))
	gate := make(chan struct{})

	val, found, err := c.Get(t.Context(), "k1", func(context.Context) ([]string, error) {
		<-gate
		return nil, errors.New("load failed")
	})
	if err != nil || found || len(val) != 0 || c.HasFailed("k1") {
		t.Fatalf("in-flight Get = %v, found=%v, err=%v, failed=%v", val, found, err, c.HasFailed("k1"))
	}

	close(gate)
	waitForCondition(t, func() bool { return c.HasFailed("k1") && reported.Load() != nil })
}

func TestDiskPersistenceAcrossTwoCacheInstances(t *testing.T) {
	dir := t.TempDir()
	c1 := cache.New[[]string]("models", cache.WithDir(dir))
	got1, found1, err1 := c1.Get(t.Context(), "agent-a", func(context.Context) ([]string, error) {
		return []string{"alpha", "beta"}, nil
	})
	if err1 != nil || !found1 || !slices.Equal(got1, []string{"alpha", "beta"}) {
		t.Fatalf("c1.Get = %v, %v, %v", got1, found1, err1)
	}

	c2 := cache.New[[]string]("models", cache.WithDir(dir), cache.WithBackground(cache.Spawn))
	refreshGate := make(chan struct{})
	got2, found2, err2 := c2.Get(t.Context(), "agent-a", func(context.Context) ([]string, error) {
		<-refreshGate
		return []string{"gamma"}, nil
	})
	if err2 != nil || !found2 || !slices.Equal(got2, []string{"alpha", "beta"}) {
		t.Fatalf("c2.Get from disk = %v, %v, %v", got2, found2, err2)
	}
	close(refreshGate)
	waitForCondition(t, func() bool {
		v, ok, err := c2.Get(t.Context(), "agent-a", nil)
		if err != nil {
			t.Fatal(err)
		}
		return ok && slices.Equal(v, []string{"gamma"})
	})
}

func TestSingleflightDeduplicatesConcurrentCallers(t *testing.T) {
	c := cache.New[string]("models", cache.WithTimeout(5*time.Second))
	var loadCount atomic.Int32
	gate := make(chan struct{})

	const callers = 8
	var wg sync.WaitGroup
	wg.Add(callers)
	results := make([]string, callers)
	errs := make([]error, callers)

	for i := range callers {
		go func(idx int) {
			defer wg.Done()
			val, _, err := c.Get(t.Context(), "shared", func(context.Context) (string, error) {
				loadCount.Add(1)
				<-gate
				return "single-result", nil
			})
			results[idx] = val
			errs[idx] = err
		}(i)
	}

	waitForCondition(t, func() bool { return loadCount.Load() == 1 })
	close(gate)
	wg.Wait()

	if count := loadCount.Load(); count != 1 {
		t.Fatalf("loadCount = %d, want 1", count)
	}
	for i := range callers {
		if errs[i] != nil || results[i] != "single-result" {
			t.Fatalf("caller %d got (%q, %v)", i, results[i], errs[i])
		}
	}
}

func TestValuesSnapshot(t *testing.T) {
	c := cache.New[[]string]("models")
	c.Put("a", []string{"m1"})
	c.Put("b", []string{"m2"})
	vals := c.Values()
	if len(vals) != 2 || !slices.Equal(vals["a"], []string{"m1"}) || !slices.Equal(vals["b"], []string{"m2"}) {
		t.Fatalf("Values() = %v", vals)
	}
}

func waitForCondition(t *testing.T, check func() bool) {
	t.Helper()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(3 * time.Second)
	for {
		if check() {
			return
		}
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("condition was not met before deadline")
		}
	}
}

func TestErrorHandlerReceivesDiskWriteError(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var reported []error
	c := cache.New[[]string](
		"models",
		cache.WithDir(filepath.Join(blocker, "sub")),
		cache.WithDisk(true),
		cache.WithErrorHandler(func(err error) { reported = append(reported, err) }),
	)

	c.Put("k1", []string{"m1"})

	if len(reported) != 1 {
		t.Fatalf("reported %d errors, want 1: %v", len(reported), reported)
	}
	var pathErr *fs.PathError
	if !errors.As(reported[0], &pathErr) || pathErr.Op != "mkdir" {
		t.Errorf("reported %v, want the error of creating the cache directory", reported[0])
	}
	if v, ok, err := c.Get(t.Context(), "k1", nil); err != nil || !ok || !slices.Equal(v, []string{"m1"}) {
		t.Errorf("the memory entry = %v, %v, %v, want it kept", v, ok, err)
	}
}

func TestErrorHandlerReceivesAValueJSONCannotEncode(t *testing.T) {
	dir := t.TempDir()
	var reported []error
	c := cache.New[float64](
		"ratios",
		cache.WithDir(dir),
		cache.WithDisk(true),
		cache.WithErrorHandler(func(err error) { reported = append(reported, err) }),
	)

	c.Put("k1", math.NaN())

	var unsupported *json.UnsupportedValueError
	if len(reported) != 1 || !errors.As(reported[0], &unsupported) {
		t.Fatalf("reported %v, want one JSON encoding error", reported)
	}
	if _, err := os.Stat(filepath.Join(dir, "ratios.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the cache file exists after a failed encoding: %v", err)
	}
}

func TestGetPluginDirIsTheDirectoryTheHostGranted(t *testing.T) {
	cacheDir, _ := plugintest.GrantStorage(t)

	got, err := cache.GetPluginDir()

	if err != nil || got != cacheDir {
		t.Errorf("GetPluginDir() = %q, %v, want %q", got, err, cacheDir)
	}
}

func TestGetDataDirIsTheDirectoryTheHostGranted(t *testing.T) {
	_, dataDir := plugintest.GrantStorage(t)

	got, err := cache.GetDataDir()

	if err != nil || got != dataDir {
		t.Errorf("GetDataDir() = %q, %v, want %q", got, err, dataDir)
	}
}

func TestAPluginTheHostGrantedNoDirectoryGetsAnError(t *testing.T) {
	t.Setenv(cache.EnvCacheDir, "")
	t.Setenv(cache.EnvDataDir, "")

	if dir, err := cache.GetPluginDir(); err == nil {
		t.Errorf("GetPluginDir() = %q, want an error", dir)
	}
	if dir, err := cache.GetDataDir(); err == nil {
		t.Errorf("GetDataDir() = %q, want an error", dir)
	}
}

func TestAMemoryCacheOfAPluginWithoutADirectoryReportsTheDiskFailure(t *testing.T) {
	t.Setenv(cache.EnvCacheDir, "")
	var reported []error
	c := cache.New[[]string]("models", cache.WithDisk(true), cache.WithErrorHandler(func(err error) { reported = append(reported, err) }))

	c.Put("k", []string{"v"})

	if len(reported) != 1 || !strings.Contains(reported[0].Error(), cache.EnvCacheDir) {
		t.Errorf("reported %v, want one error mentioning %s", reported, cache.EnvCacheDir)
	}
}

func TestTheDiskCacheIsStoredInTheGrantedDirectory(t *testing.T) {
	cacheDir, _ := plugintest.GrantStorage(t)
	first := cache.New[[]string]("models", cache.WithDisk(true))
	first.Put("k", []string{"v"})

	second := cache.New[[]string]("models", cache.WithDisk(true))
	got, found, err := second.Get(t.Context(), "k", nil)

	if err != nil || !found || !slices.Equal(got, []string{"v"}) {
		t.Errorf("Get() = %v, %v, %v, want the entry the first cache wrote", got, found, err)
	}
	if _, err := os.Stat(filepath.Join(cacheDir, "models.json")); err != nil {
		t.Errorf("the cache file is not in the granted directory: %v", err)
	}
}

func TestGetSharedDirIsTheDirectoryTheHostShares(t *testing.T) {
	shared := plugintest.GrantSharedStorage(t)

	got, err := cache.GetSharedDir()

	if err != nil || got != shared {
		t.Errorf("GetSharedDir() = %q, %v, want %q", got, err, shared)
	}
}

func TestAHostThatSharesNothingProvidesNoSharedDirectory(t *testing.T) {
	t.Setenv(cache.EnvSharedDir, "")

	if dir, err := cache.GetSharedDir(); err == nil {
		t.Errorf("GetSharedDir() = %q, want an error", dir)
	}
}

func newFakeClock(start time.Time) *clocktest.Fake {
	source := new(clocktest.Fake)
	source.Set(start)
	return source
}

func TestADiskEntryPastItsTTLIsLoadedAgainAfterARestart(t *testing.T) {
	dir := t.TempDir()
	now := newFakeClock(time.Unix(6000, 0))
	before := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithClock(now))
	before.Put("k", []string{"old"})
	now.Advance(2 * time.Hour)

	after := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithClock(now))
	var calls int
	got, found, err := after.Get(t.Context(), "k", func(context.Context) ([]string, error) {
		calls++
		return []string{"new"}, nil
	})

	if err != nil || !found || !slices.Equal(got, []string{"new"}) || calls != 1 {
		t.Errorf("Get() = %v, %v, %v (calls=%d), want the list loaded again", got, found, err, calls)
	}
}

func TestADiskEntryWithinItsTTLIsServedAfterARestart(t *testing.T) {
	dir := t.TempDir()
	now := newFakeClock(time.Unix(6000, 0))
	before := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithClock(now))
	before.Put("k", []string{"kept"})
	now.Advance(30 * time.Minute)

	after := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithClock(now))
	var calls int
	got, found, err := after.Get(t.Context(), "k", func(context.Context) ([]string, error) {
		calls++
		return []string{"new"}, nil
	})

	if err != nil || !found || !slices.Equal(got, []string{"kept"}) || calls != 0 {
		t.Errorf("Get() = %v, %v, %v (calls=%d), want the list from disk", got, found, err, calls)
	}
}

func TestAnAsyncDiskEntryPastItsTTLIsRefreshedAfterAReadWithoutALoader(t *testing.T) {
	dir := t.TempDir()
	now := newFakeClock(time.Unix(6000, 0))
	before := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithBackground(cache.Spawn), cache.WithClock(now))
	before.Put("k", []string{"old"})
	now.Advance(2 * time.Hour)

	after := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithBackground(cache.Spawn), cache.WithClock(now))
	if got, found, err := after.Get(t.Context(), "k", nil); err != nil || !found || !slices.Equal(got, []string{"old"}) {
		t.Fatalf("Get() without a loader = %v, %v, %v, want the list from disk", got, found, err)
	}
	if _, _, err := after.Get(t.Context(), "k", func(context.Context) ([]string, error) {
		return []string{"new"}, nil
	}); err != nil {
		t.Fatal(err)
	}

	waitForCondition(t, func() bool {
		got, found, err := after.Get(t.Context(), "k", nil)
		return err == nil && found && slices.Equal(got, []string{"new"})
	})
}

func TestAnAsyncDiskEntryWithinItsTTLIsServedWithoutALoad(t *testing.T) {
	dir := t.TempDir()
	now := newFakeClock(time.Unix(6000, 0))
	before := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithBackground(cache.Spawn), cache.WithClock(now))
	before.Put("k", []string{"kept"})
	now.Advance(30 * time.Minute)

	var spawned atomic.Int32
	after := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithBackground(func(fn func()) {
		spawned.Add(1)
		fn()
	}), cache.WithClock(now))
	var calls atomic.Int32
	got, found, err := after.Get(t.Context(), "k", func(context.Context) ([]string, error) {
		calls.Add(1)
		return []string{"new"}, nil
	})

	if err != nil || !found || !slices.Equal(got, []string{"kept"}) || calls.Load() != 0 || spawned.Load() != 0 {
		t.Errorf("Get() = %v, %v, %v (calls=%d spawned=%d), want the list from disk and no load", got, found, err, calls.Load(), spawned.Load())
	}
}

func TestAnAsyncDiskEntryPastItsTTLIsServedAndRefreshedOnce(t *testing.T) {
	dir := t.TempDir()
	now := newFakeClock(time.Unix(6000, 0))
	before := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithBackground(cache.Spawn), cache.WithClock(now))
	before.Put("k", []string{"old"})
	now.Advance(2 * time.Hour)

	after := cache.New[[]string]("models", cache.WithDir(dir), cache.WithTTL(time.Hour), cache.WithBackground(cache.Spawn), cache.WithClock(now))
	var calls atomic.Int32
	load := func(context.Context) ([]string, error) {
		calls.Add(1)
		return []string{"new"}, nil
	}
	got, found, err := after.Get(t.Context(), "k", load)
	if err != nil || !found || !slices.Equal(got, []string{"old"}) {
		t.Fatalf("Get() = %v, %v, %v, want the list from disk", got, found, err)
	}

	waitForCondition(t, func() bool {
		v, ok, err := after.Get(t.Context(), "k", load)
		return err == nil && ok && slices.Equal(v, []string{"new"})
	})
	if calls.Load() != 1 {
		t.Errorf("loaded %d times, want once", calls.Load())
	}
}

func TestTheZeroCacheStoresLoadsAndRecordsFailures(t *testing.T) {
	var c cache.Cache[string]
	c.Put("k1", "v1")

	if v, ok, err := c.Get(t.Context(), "k1", nil); err != nil || !ok || v != "v1" {
		t.Errorf("Get(k1) = %q, %v, %v, want v1", v, ok, err)
	}
	if v, ok, err := c.Get(t.Context(), "k2", func(context.Context) (string, error) { return "v2", nil }); err != nil || !ok || v != "v2" {
		t.Errorf("Get(k2) = %q, %v, %v, want v2", v, ok, err)
	}
}

func TestAFailedLoadOfTheZeroCacheIsRecorded(t *testing.T) {
	var c cache.Cache[string]

	_, _, err := c.Get(t.Context(), "fail", func(context.Context) (string, error) { return "", errors.New("fail") })

	if err == nil || !c.HasFailed("fail") {
		t.Errorf("Get() = %v, HasFailed = %v, want the error recorded", err, c.HasFailed("fail"))
	}
}

func TestALoadHasADeadlineOnlyWithATimeout(t *testing.T) {
	for name, tc := range map[string]struct {
		options []cache.Option
		want    bool
	}{
		"with a timeout":    {[]cache.Option{cache.WithClock(nil), cache.WithTimeout(50 * time.Millisecond)}, true},
		"without a timeout": {[]cache.Option{cache.WithClock(newFakeClock(time.Time{})), cache.WithFailureBackoff(time.Second)}, false},
	} {
		t.Run(name, func(t *testing.T) {
			var hasDeadline bool
			got, _, err := cache.New[string]("models", tc.options...).Get(t.Context(), "k", func(ctx context.Context) (string, error) {
				_, hasDeadline = ctx.Deadline()
				return "ok", nil
			})
			if err != nil || got != "ok" || hasDeadline != tc.want {
				t.Errorf("Get() = %q, %v, the load has a deadline: %v, want %v", got, err, hasDeadline, tc.want)
			}
		})
	}
}

func TestAnAbsentKeyWithoutALoaderIsAnError(t *testing.T) {
	if _, _, err := cache.New[string]("models").Get(t.Context(), "missing", nil); err == nil {
		t.Error("Get() returned no error")
	}
}

func TestAnUnnamedCacheMakesNoFile(t *testing.T) {
	dir := t.TempDir()
	var reported []error
	c := cache.New[string]("", cache.WithDir(dir), cache.WithDisk(true), cache.WithErrorHandler(func(err error) { reported = append(reported, err) }))

	c.Put("k", "v")

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 || len(reported) != 0 {
		t.Errorf("the directory holds %v (%v), reported %v, want nothing", entries, err, reported)
	}
}

func TestAnEmptyListMakesNoFile(t *testing.T) {
	dir := t.TempDir()

	cache.New[[]string]("models", cache.WithDir(dir), cache.WithDisk(true)).Put("empty", []string{})

	if _, err := os.Stat(filepath.Join(dir, "models.json")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the cache file exists: %v", err)
	}
}

func writeCacheFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAnEntryThatCannotBeReadFromDiskIsLoaded(t *testing.T) {
	for name, tc := range map[string]struct{ content, key string }{
		"a damaged file": {`{"k1":{"value":["corrupt"]},"k2":bad}`, "k1"},
		"an empty list":  {`{"empty":{"value":[]}}`, "empty"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeCacheFile(t, dir, "models.json", tc.content)

			got, found, err := cache.New[[]string]("models", cache.WithDir(dir)).Get(t.Context(), tc.key, func(context.Context) ([]string, error) {
				return []string{"fresh"}, nil
			})

			if err != nil || !found || !slices.Equal(got, []string{"fresh"}) {
				t.Errorf("Get() = %v, %v, %v, want the loaded list", got, found, err)
			}
		})
	}
}

func TestAWriteOverADamagedFileReportsIt(t *testing.T) {
	dir := t.TempDir()
	writeCacheFile(t, dir, "models.json", `{"k1":{"value":["corrupt"]},"k2":bad}`)
	var reported []error
	c := cache.New[[]string]("models", cache.WithDir(dir), cache.WithDisk(true), cache.WithErrorHandler(func(err error) { reported = append(reported, err) }))

	c.Put("k3", []string{"valid"})

	if len(reported) == 0 {
		t.Error("nothing was reported")
	}
}

func TestAStaleEntryReadWithoutALoaderStartsNoLoad(t *testing.T) {
	now := newFakeClock(time.Unix(5000, 0))
	var spawned, reported int
	c := cache.New[string]("", cache.WithBackground(func(run func()) {
		spawned++
		run()
	}), cache.WithTTL(time.Second), cache.WithClock(now), cache.WithErrorHandler(func(error) { reported++ }))
	c.Put("a", "stale")
	now.Advance(5 * time.Second)

	got, found, err := c.Get(t.Context(), "a", nil)

	if err != nil || !found || got != "stale" {
		t.Errorf("Get() = %q, %v, %v, want the stale entry", got, found, err)
	}
	if spawned != 0 || reported != 0 || c.HasFailed("a") {
		t.Errorf("spawned = %d, reported = %d, failed = %v, want no load", spawned, reported, c.HasFailed("a"))
	}
}

func TestASecondReadDuringABackgroundLoadStartsNoOther(t *testing.T) {
	dir := t.TempDir()
	now := newFakeClock(time.Unix(5000, 0))
	c := cache.New[[]string]("inflight", cache.WithDir(dir), cache.WithBackground(cache.Spawn), cache.WithTTL(time.Second), cache.WithClock(now))

	for _, tc := range []struct {
		name string
		kept []string
		load string
	}{
		{"an absent entry", nil, "loaded"},
		{"a stale entry", []string{"loaded"}, "revalidated"},
	} {
		started, gate := make(chan struct{}), make(chan struct{})
		first, isFirstFound, firstErr := c.Get(t.Context(), "k", func(context.Context) ([]string, error) {
			close(started)
			<-gate
			return []string{tc.load}, nil
		})
		<-started
		writeCacheFile(t, dir, "inflight.json", `{"k":{"value":["from-disk"]}}`)
		second, isSecondFound, secondErr := c.Get(t.Context(), "k", func(context.Context) ([]string, error) {
			t.Errorf("%s: a second load started", tc.name)
			return nil, nil
		})
		close(gate)

		if firstErr != nil || secondErr != nil || isFirstFound != (tc.kept != nil) || isSecondFound != (tc.kept != nil) ||
			!slices.Equal(first, tc.kept) || !slices.Equal(second, tc.kept) {
			t.Errorf("%s: read %v (%v), then %v (%v), want %v", tc.name, first, firstErr, second, secondErr, tc.kept)
		}
		waitForCondition(t, func() bool {
			got, found, err := c.Get(t.Context(), "k", nil)
			return err == nil && found && slices.Equal(got, []string{tc.load})
		})
		now.Advance(5 * time.Second)
	}
}
