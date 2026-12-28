package provision

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func newTestProvisioner(t *testing.T, offline bool) *FileProvisioner {
	t.Helper()
	return NewFileProvisioner(Config{
		Dir: t.TempDir(), Offline: offline, Discovery: discovery{dirs: []string{}}, Clock: testsupport.NewClockAt(time.Unix(0, 0)),
		Backoff: backoff{attempts: 3, first: time.Millisecond, sleep: func(context.Context, time.Duration) error { return nil }},
	})
}

func newModelRequirement(address string, data []byte) manifest.DependencyRequirement {
	return manifest.DependencyRequirement{ID: "whisper", Kind: manifest.DependencyKindModel, Version: "1", SourceURL: address, ChecksumSHA256: sumOf(data)}
}

type fakeProvisioner struct {
	id       string
	kind     manifest.DependencyKind
	calls    atomic.Int32
	resolves atomic.Int32
	gate     chan struct{}
}

func (f *fakeProvisioner) Resolve(req manifest.DependencyRequirement) (plugin.ResolvedDependency, plugin.DependencyState, error) {
	f.resolves.Add(1)
	return plugin.ResolvedDependency{ID: req.ID, PrimaryPath: "/planned/" + req.ID}, plugin.DependencyStateMissing, nil
}

func (f *fakeProvisioner) CanProvision(req manifest.DependencyRequirement) bool {
	return req.Kind == f.kind && (f.id == "" || req.ID == f.id)
}

func (f *fakeProvisioner) Provision(ctx context.Context, req manifest.DependencyRequirement, onProgress func(plugin.DependencyStatus)) (plugin.ResolvedDependency, error) {
	f.calls.Add(1)
	onProgress(plugin.DependencyStatus{BytesDownloaded: 1, BytesTotal: 2})
	if f.gate != nil {
		select {
		case <-f.gate:
		case <-ctx.Done():
			return plugin.ResolvedDependency{}, ctx.Err()
		}
	}
	onProgress(plugin.DependencyStatus{BytesDownloaded: 2, BytesTotal: 2})
	return plugin.ResolvedDependency{ID: req.ID, PrimaryPath: "/p/" + req.ID}, nil
}

func TestRegistry_RoutesRequirementByKind(t *testing.T) {
	onnx := &fakeProvisioner{id: "onnxruntime", kind: manifest.DependencyKindRuntime}
	models := &fakeProvisioner{kind: manifest.DependencyKindModel}
	registry := NewObservedRegistry(nil, onnx, models)

	if _, err := registry.Provision(t.Context(), manifest.DependencyRequirement{ID: "onnxruntime", Kind: manifest.DependencyKindRuntime}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Provision(t.Context(), manifest.DependencyRequirement{ID: "m", Kind: manifest.DependencyKindModel}, nil); err != nil {
		t.Fatal(err)
	}
	if onnx.calls.Load() != 1 || models.calls.Load() != 1 {
		t.Errorf("onnx ran %d times and models %d, want one each", onnx.calls.Load(), models.calls.Load())
	}
	_, err := registry.Provision(t.Context(), manifest.DependencyRequirement{ID: "d", Kind: manifest.DependencyKindDataset}, nil)
	if !errors.Is(err, plugin.ErrNoProvisioner) {
		t.Errorf("err = %v, want ErrNoProvisioner", err)
	}
	if registry.CanProvision(manifest.DependencyRequirement{ID: "d", Kind: manifest.DependencyKindDataset}) {
		t.Error("the registry claims to provision a dataset nothing handles")
	}
}

func TestRegistry_ConcurrentRequestsShareOneRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		provisioner := &fakeProvisioner{kind: manifest.DependencyKindModel, gate: make(chan struct{})}
		registry := NewObservedRegistry(nil, provisioner)
		req := manifest.DependencyRequirement{ID: "m", Kind: manifest.DependencyKindModel, Version: "1"}

		const callers = 5
		var heard [callers]atomic.Int32
		var finished sync.WaitGroup
		finished.Add(callers)
		for i := range callers {
			go func() {
				defer finished.Done()
				_, err := registry.Provision(t.Context(), req, func(plugin.DependencyStatus) { heard[i].Add(1) })
				if err != nil {
					t.Error(err)
				}
			}()
		}
		synctest.Wait()
		if !registry.flights.isRunning(req.GetIdentity()) {
			t.Fatal("the flight did not start")
		}
		close(provisioner.gate)
		finished.Wait()

		if got := provisioner.calls.Load(); got != 1 {
			t.Errorf("the provisioner ran %d times, want 1", got)
		}
		for i := range heard {
			if heard[i].Load() == 0 {
				t.Errorf("caller %d heard no progress", i)
			}
		}
	})
}

func TestDownloadVerifiesChecksumAndWritesToCachePath(t *testing.T) {
	data := bytes.Repeat([]byte("model-bytes"), 5000)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "w.bin", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	provisioner := newTestProvisioner(t, false)
	provisioner.cfg.Client = server.Client()
	req := newModelRequirement(server.URL+"/w.bin", data)

	var progressed atomic.Int32
	resolved, err := provisioner.Provision(t.Context(), req, func(plugin.DependencyStatus) { progressed.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(provisioner.cfg.Dir, "model", "whisper")
	if !strings.HasPrefix(resolved.RootPath, wantDir) || filepath.Base(resolved.PrimaryPath) != "w.bin" {
		t.Errorf("resolved %+v, want under %s", resolved, wantDir)
	}
	got, err := os.ReadFile(resolved.PrimaryPath)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("the file holds the wrong bytes: %v", err)
	}
	if !isReady(resolved.RootPath) {
		t.Error("the .ready sentinel is missing")
	}
	if progressed.Load() == 0 {
		t.Error("no progress was reported")
	}
	if resolved.EnvVars["NUMEN_DEPENDENCY_WHISPER"] != resolved.PrimaryPath {
		t.Errorf("env = %v", resolved.EnvVars)
	}
	left, leftErr := filepath.Glob(filepath.Join(resolved.RootPath, tempPrefix+"*"))
	if leftErr != nil {
		t.Fatal(leftErr)
	}
	if len(left) != 0 {
		t.Errorf("temporary files remain: %v", left)
	}

	// A second provisioning is served from the folder with the server gone.
	server.Close()
	again, err := provisioner.Provision(t.Context(), req, nil)
	if err != nil || again.PrimaryPath != resolved.PrimaryPath {
		t.Errorf("second provision = %+v, %v", again, err)
	}
}

func TestADownloadResumesFromAPartialFile(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789"), 4000)
	var ranges []string
	var mu sync.Mutex
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		ranges = append(ranges, r.Header.Get("Range"))
		mu.Unlock()
		http.ServeContent(w, r, "w.bin", time.Time{}, bytes.NewReader(data))
	}))
	defer server.Close()
	provisioner := newTestProvisioner(t, false)
	provisioner.cfg.Client = server.Client()
	req := newModelRequirement(server.URL+"/w.bin", data)
	dir, dirErr := provisioner.getDir(req)
	if dirErr != nil {
		t.Fatal(dirErr)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, tempPrefix+"left-over"), data[:15000], 0o644); err != nil {
		t.Fatal(err)
	}

	resolved, err := provisioner.Provision(t.Context(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, gotErr := os.ReadFile(resolved.PrimaryPath)
	if gotErr != nil {
		t.Fatal(gotErr)
	}
	if !bytes.Equal(got, data) {
		t.Error("the resumed file holds the wrong bytes")
	}
	if len(ranges) != 1 || ranges[0] != "bytes=15000-" {
		t.Errorf("Range headers = %q, want bytes=15000-", ranges)
	}
}

func TestDownloadWithChecksumMismatchKeepsFolderEmpty(t *testing.T) {
	data := []byte("the real bytes")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := w.Write([]byte("tampered bytes")); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	provisioner := newTestProvisioner(t, false)
	provisioner.cfg.Client = server.Client()
	req := newModelRequirement(server.URL+"/w.bin", data)

	_, err := provisioner.Provision(t.Context(), req, nil)
	if !errors.Is(err, ErrChecksum) {
		t.Fatalf("err = %v, want ErrChecksum", err)
	}
	dir, dirErr := provisioner.getDir(req)
	if dirErr != nil {
		t.Fatal(dirErr)
	}
	entries, entriesErr := os.ReadDir(dir)
	if entriesErr != nil {
		t.Fatal(entriesErr)
	}
	for _, entry := range entries {
		t.Errorf("%s was left in the folder", entry.Name())
	}
}

func TestAnOfflineMachineFetchesNothing(t *testing.T) {
	provisioner := newTestProvisioner(t, true)
	_, err := provisioner.Provision(t.Context(), newModelRequirement("https://example.invalid/w.bin", []byte("x")), nil)
	if !errors.Is(err, ErrOffline) {
		t.Errorf("err = %v, want ErrOffline", err)
	}
}

func TestTheMachineIsSearchedBeforeTheNetwork(t *testing.T) {
	bin := t.TempDir()
	program := filepath.Join(bin, "ffmpeg")
	if err := os.WriteFile(program, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	provisioner := newTestProvisioner(t, true)
	provisioner.cfg.Discovery = discovery{dirs: []string{bin}}

	resolved, err := provisioner.Provision(t.Context(), manifest.DependencyRequirement{ID: "ffmpeg", Kind: manifest.DependencyKindBinary}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.PrimaryPath != program {
		t.Errorf("PrimaryPath = %s, want %s", resolved.PrimaryPath, program)
	}
}

func TestTheLoaderCacheNamesALibrary(t *testing.T) {
	cache := []byte("2 libs found in cache\n\tlibfoo.so.1 (libc6,x86-64) => /usr/lib/libfoo.so.1\n\tlibbar.so (libc6) => /usr/lib/libbar.so\n")
	if got := findInLoaderCache(cache, "foo"); got != "/usr/lib/libfoo.so.1" {
		t.Errorf("found %q", got)
	}
	if got := findInLoaderCache(cache, "baz"); got != "" {
		t.Errorf("found %q for a library the cache lacks", got)
	}
}

func TestTheCacheLockExcludesAnotherHolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	release, err := lockFile(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	if _, err := lockFile(ctx, path); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second lock err = %v, want a wait that ended", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	again, err := lockFile(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := again(); err != nil {
		t.Fatal(err)
	}
}

func TestARenameIsRetriedWhileAccessIsDenied(t *testing.T) {
	var attempts int
	policy := backoff{attempts: 5, first: time.Millisecond, sleep: func(context.Context, time.Duration) error { return nil }}
	err := retry(t.Context(), policy, func(error) bool { return true }, func() error {
		attempts++
		if attempts < 3 {
			return os.ErrPermission
		}
		return nil
	})
	if err != nil || attempts != 3 {
		t.Errorf("err = %v after %d attempts, want success on the third", err, attempts)
	}
	attempts = 0
	err = retry(t.Context(), policy, func(error) bool { return false }, func() error { attempts++; return os.ErrPermission })
	if err == nil || attempts != 1 {
		t.Errorf("an error that is not retried ran %d times", attempts)
	}
}

func TestTheCacheFolderNamesKindIdVersionAndPlatform(t *testing.T) {
	dir := getDependencyDir("/root", "model", "../x/y", "1.0")
	if !strings.HasPrefix(dir, filepath.Join("/root", "model", ".._x_y", "1.0-")) {
		t.Errorf("dir = %s", dir)
	}
	if getDependencyDir("/r", "model", "..", "") == filepath.Join("/r", "model", "..") {
		t.Error("a parent folder id escaped the root")
	}
}

func TestARunContinuesWhenEveryCallerStopsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		provisioner := &fakeProvisioner{kind: manifest.DependencyKindModel, gate: make(chan struct{})}
		registry := NewObservedRegistry(nil, provisioner)
		req := manifest.DependencyRequirement{ID: "m", Kind: manifest.DependencyKindModel}
		ctx, cancel := context.WithCancel(t.Context())
		errs := make(chan error, 1)
		go func() {
			_, err := registry.Provision(ctx, req, nil)
			errs <- err
		}()
		synctest.Wait()
		if !registry.flights.isRunning(req.GetIdentity()) {
			t.Fatal("the flight did not start")
		}
		cancel()
		if err := <-errs; !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want canceled", err)
		}
		if !registry.flights.isRunning(req.GetIdentity()) {
			t.Fatal("the run ended when its only caller left")
		}

		close(provisioner.gate)
		synctest.Wait()
		if registry.flights.isRunning(req.GetIdentity()) {
			t.Fatal("the flight did not finish after gate closed")
		}
		if got := provisioner.calls.Load(); got != 1 {
			t.Errorf("the provisioner ran %d times before the run ended, want 1", got)
		}

		resolved, err := registry.Provision(t.Context(), req, nil)
		if err != nil || resolved.ID != "m" {
			t.Errorf("a caller after the run got %+v, %v, want the dependency", resolved, err)
		}
	})
}

func (g *flightGroup) isRunning(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	_, ok := g.flights[key]
	return ok
}

func TestNewFileProvisionerDefaultsAndOverrides(t *testing.T) {
	t.Setenv("NUMEN_TEST_ENV_KEY", "from-process-env")

	p := NewFileProvisioner(Config{})
	if p.cfg.Client == nil {
		t.Fatal("default Client is nil")
	}
	if p.cfg.Discovery.dirs == nil && p.cfg.Discovery.runLdconfig == nil {
		t.Fatal("default Discovery was not initialized")
	}
	if p.cfg.Backoff.attempts <= 0 {
		t.Fatalf("default Backoff.attempts = %d, want > 0", p.cfg.Backoff.attempts)
	}
	if p.cfg.GetEnv == nil || p.cfg.GetEnv("NUMEN_TEST_ENV_KEY") != "from-process-env" {
		t.Fatal("default GetEnv did not read process environment")
	}

	// Custom Backoff{attempts: 1} is preserved.
	p1 := NewFileProvisioner(Config{Backoff: backoff{attempts: 1}})
	if p1.cfg.Backoff.attempts != 1 {
		t.Fatalf("Backoff.attempts = %d, want 1", p1.cfg.Backoff.attempts)
	}

	// Custom Discovery with empty dirs slice is preserved.
	p2 := NewFileProvisioner(Config{Discovery: discovery{dirs: []string{}}})
	if len(p2.cfg.Discovery.dirs) != 0 || p2.cfg.Discovery.runLdconfig != nil {
		t.Fatalf("custom empty Discovery was overwritten: %+v", p2.cfg.Discovery)
	}

	// Custom Discovery with only runLdconfig is preserved.
	called := false
	p3 := NewFileProvisioner(Config{Discovery: discovery{runLdconfig: func() []byte {
		called = true
		return nil
	}}})
	if p3.cfg.Discovery.dirs != nil {
		t.Fatalf("custom runLdconfig Discovery had dirs overwritten: %v", p3.cfg.Discovery.dirs)
	}
	if out := p3.cfg.Discovery.runLdconfig(); out != nil || !called {
		t.Fatalf("custom runLdconfig was not preserved: called=%v out=%v", called, out)
	}
}

func TestFileProvisionerCanProvision(t *testing.T) {
	p := newTestProvisioner(t, true)
	cases := []struct {
		name string
		req  manifest.DependencyRequirement
		want bool
	}{
		{
			name: "source URL only",
			req:  manifest.DependencyRequirement{Kind: manifest.DependencyKindDataset, SourceURL: "https://example.invalid/a"},
			want: true,
		},
		{
			name: "source URLs only",
			req:  manifest.DependencyRequirement{Kind: manifest.DependencyKindDataset, SourceURLs: []string{"https://example.invalid/a"}},
			want: true,
		},
		{
			name: "platform sources only",
			req:  manifest.DependencyRequirement{Kind: manifest.DependencyKindDataset, Sources: []manifest.DependencySource{{SourceURL: "https://example.invalid/a"}}},
			want: true,
		},
		{
			name: "binary kind without URL",
			req:  manifest.DependencyRequirement{Kind: manifest.DependencyKindBinary},
			want: true,
		},
		{
			name: "runtime kind without URL",
			req:  manifest.DependencyRequirement{Kind: manifest.DependencyKindRuntime},
			want: true,
		},
		{
			name: "model kind without URL",
			req:  manifest.DependencyRequirement{Kind: manifest.DependencyKindModel},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.CanProvision(tc.req); got != tc.want {
				t.Fatalf("CanProvision(%+v) = %v, want %v", tc.req, got, tc.want)
			}
		})
	}
}

func TestFileProvisionerDirAndLockErrors(t *testing.T) {
	req := manifest.DependencyRequirement{
		ID:             "tool",
		Kind:           manifest.DependencyKindModel,
		Version:        "1",
		SourceURL:      "https://example.invalid/tool.bin",
		ChecksumSHA256: sumOf([]byte("x")),
	}

	t.Run("empty Dir returns ErrNoFolder from Provision and Resolve", func(t *testing.T) {
		p := NewFileProvisioner(Config{Discovery: discovery{dirs: []string{}}})
		if _, err := p.Provision(t.Context(), req, nil); !errors.Is(err, ErrNoFolder) {
			t.Fatalf("Provision err = %v, want ErrNoFolder", err)
		}
		if _, _, err := p.Resolve(req); !errors.Is(err, ErrNoFolder) {
			t.Fatalf("Resolve err = %v, want ErrNoFolder", err)
		}
	})

	t.Run("MkdirAll failure propagates from Provision", func(t *testing.T) {
		blocker := filepath.Join(t.TempDir(), "not-a-dir")
		if err := os.WriteFile(blocker, []byte("file"), 0o644); err != nil {
			t.Fatal(err)
		}
		p := NewFileProvisioner(Config{Dir: blocker, Discovery: discovery{dirs: []string{}}})
		if _, err := p.Provision(t.Context(), req, nil); err == nil {
			t.Fatal("expected MkdirAll error when Dir is a file")
		}
	})

	t.Run("lockFile failure propagates when lock is held and context is canceled", func(t *testing.T) {
		p := newTestProvisioner(t, true)
		dir, err := p.getDir(req)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
			t.Fatal(err)
		}
		release, err := lockFile(t.Context(), dir+".lock")
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := release(); err != nil {
				t.Error(err)
			}
		}()

		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := p.Provision(canceled, req, nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("Provision err = %v, want context.Canceled", err)
		}
	})
}

func TestFileProvisionerBinaryChmodAndDirPermissions(t *testing.T) {
	data := []byte("#!/bin/sh\necho hi\n")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write(data); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()

	p := newTestProvisioner(t, false)
	p.cfg.Client = server.Client()
	req := manifest.DependencyRequirement{
		ID:             "mybin",
		Kind:           manifest.DependencyKindBinary,
		Version:        "1",
		SourceURL:      server.URL + "/mybin",
		ChecksumSHA256: sumOf(data),
	}

	resolved, err := p.Provision(t.Context(), req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != windowsOS {
		controlDir := filepath.Join(t.TempDir(), "control")
		if err := os.MkdirAll(controlDir, 0o755); err != nil {
			t.Fatal(err)
		}
		controlInfo, err := os.Stat(controlDir)
		if err != nil {
			t.Fatal(err)
		}
		dirInfo, err := os.Stat(resolved.RootPath)
		if err != nil {
			t.Fatal(err)
		}
		if dirInfo.Mode().Perm() != controlInfo.Mode().Perm() {
			t.Fatalf("dependency dir mode = %o, want %o", dirInfo.Mode().Perm(), controlInfo.Mode().Perm())
		}
		binInfo, err := os.Stat(resolved.PrimaryPath)
		if err != nil {
			t.Fatal(err)
		}
		if binInfo.Mode().Perm() != 0o755 {
			t.Fatalf("binary mode = %o, want 0755", binInfo.Mode().Perm())
		}
	}
}
