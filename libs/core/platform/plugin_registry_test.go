package platform

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type movingClock struct{ now time.Time }

func (c *movingClock) Now() time.Time { return c.now }

func TestAFailedReadOfThePluginRegistryIsRepeatedAfterFiveMinutes(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	t.Setenv(registryURLVariable, server.URL)
	start := time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)
	clock := &movingClock{now: start}
	stderr := captureStderr(t)
	reader := openPluginRegistry(func() error { return nil }, clock)

	for _, read := range []struct {
		after time.Duration
		want  int32
	}{
		{after: 0, want: 1},
		{after: 5*time.Minute - time.Second, want: 1},
		{after: 5 * time.Minute, want: 2},
	} {
		clock.now = start.Add(read.after)
		reader.ReadSecurity(t.Context())
		if got := requests.Load(); got != read.want {
			t.Errorf("requests %v after the first failed read = %d, want %d", read.after, got, read.want)
		}
	}
	if got, want := strings.Count(stderr(), "numen: read the plugin registry: "), 2; got != want {
		t.Errorf("failed reads reported = %d, want %d", got, want)
	}
}

func TestARequestOfThePluginRegistryGivesUpAfterTenSeconds(t *testing.T) {
	if registryTimeout != 10*time.Second {
		t.Errorf("registry request timeout = %v, want 10s", registryTimeout)
	}
}

func TestThePluginRegistryIsCachedInTheUserCacheFolder(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("LocalAppData", t.TempDir())
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}

	if got, want := getRegistryCachePath(), filepath.Join(cacheDir, "numen", "plugin-registry.json"); got != want {
		t.Errorf("registry cache = %s, want %s", got, want)
	}
}

func TestThePluginRegistryIsCachedInTheTemporaryFolderWithoutAUserCacheFolder(t *testing.T) {
	temp, _ := removeUserFolders(t)

	if got, want := getRegistryCachePath(), filepath.Join(temp, "numen", "plugin-registry.json"); got != want {
		t.Errorf("registry cache = %s, want %s", got, want)
	}
}

// captureStderr sends the standard error of the process into a pipe until the test ends, and returns what reads
// everything written to it so far, closing the pipe.
func captureStderr(t *testing.T) func() string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stderr
	os.Stderr = w
	t.Cleanup(func() { os.Stderr = original })
	return func() string {
		os.Stderr = original
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		out, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
}
