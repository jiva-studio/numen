package provision

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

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

func TestFileProvisionerFetchFallbackAndUnknownLengthProgress(t *testing.T) {
	t.Run("falls back to req.SizeBytes when response ContentLength is unknown", func(t *testing.T) {
		clock := testsupport.NewClockAt(time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC))
		data := []byte("0123456789")
		p := newTestProvisioner(t, false)
		p.cfg.Clock = clock
		p.cfg.Client = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				body := io.NopCloser(&steppedReader{
					clock: clock,
					chunks: []steppedChunk{
						{data: data[:5], advance: progressInterval},
						{data: data[5:], advance: progressInterval},
					},
				})
				return &http.Response{
					StatusCode:    http.StatusOK,
					Status:        "200 OK",
					ContentLength: -1,
					Body:          body,
				}, nil
			}),
		}

		req := manifest.DependencyRequirement{
			ID:             "sized",
			Kind:           manifest.DependencyKindModel,
			Version:        "1",
			SourceURL:      "https://example.invalid/sized.bin",
			ChecksumSHA256: sumOf(data),
			SizeBytes:      20,
		}
		var mu sync.Mutex
		var seen []plugin.DependencyStatus
		if _, err := p.Provision(t.Context(), req, func(st plugin.DependencyStatus) {
			mu.Lock()
			seen = append(seen, st)
			mu.Unlock()
		}); err != nil {
			t.Fatal(err)
		}

		foundFallback := false
		for _, st := range seen {
			if st.BytesDownloaded == 5 && st.BytesTotal == 20 && st.ProgressPercent == 25 {
				foundFallback = true
			}
		}
		if !foundFallback {
			t.Fatalf("expected progress with fallback SizeBytes=20 and 25%%, got %+v", seen)
		}
	})

	t.Run("stops trying mirror URLs when context is canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var calls atomic.Int32
		p := newTestProvisioner(t, false)
		p.cfg.Client = &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				calls.Add(1)
				cancel()
				return nil, context.Canceled
			}),
		}

		req := manifest.DependencyRequirement{
			ID:             "mirror",
			Kind:           manifest.DependencyKindModel,
			Version:        "1",
			SourceURLs:     []string{"https://mirror1.invalid/a.bin", "https://mirror2.invalid/a.bin"},
			ChecksumSHA256: sumOf([]byte("x")),
		}
		if _, err := p.Provision(ctx, req, nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if calls.Load() != 1 {
			t.Fatalf("tried %d mirrors after cancellation, want 1", calls.Load())
		}
	})
}

func TestProvisionHelpers(t *testing.T) {
	t.Run("getReadySum prefers MemberSHA256 for archives", func(t *testing.T) {
		if got := getReadySum(manifest.DependencySource{ChecksumSHA256: "arch", ArchiveMember: "bin/a", MemberSHA256: "mem"}); got != "mem" {
			t.Fatalf("got %q, want mem", got)
		}
		if got := getReadySum(manifest.DependencySource{ChecksumSHA256: "arch"}); got != "arch" {
			t.Fatalf("got %q, want arch", got)
		}
	})

	t.Run("getPercent handles non-positive totals and computes percentage", func(t *testing.T) {
		if got := getPercent(50, 0); got != 0 {
			t.Fatalf("getPercent(50, 0) = %v, want 0", got)
		}
		if got := getPercent(50, -10); got != 0 {
			t.Fatalf("getPercent(50, -10) = %v, want 0", got)
		}
		if got := getPercent(1, 4); got != 25 {
			t.Fatalf("getPercent(1, 4) = %v, want 25", got)
		}
	})

	t.Run("getFileName and pickFileName edge cases", func(t *testing.T) {
		req := manifest.DependencyRequirement{ID: "my-tool", Kind: manifest.DependencyKindModel, Metadata: map[string]string{"fileName": "custom.bin"}}
		got, err := getFileName(req, manifest.DependencySource{SourceURL: "https://example.invalid/archive.tar.gz", ArchiveMember: "bin/tool"})
		if err != nil || got != "archive.tar.gz" {
			t.Fatalf("archive with fileName metadata = (%q, %v), want (archive.tar.gz, nil)", got, err)
		}

		reqNoMeta := manifest.DependencyRequirement{ID: "my-tool", Kind: manifest.DependencyKindModel}
		if _, err := getFileName(reqNoMeta, manifest.DependencySource{SourceURL: "://bad-url"}); err == nil {
			t.Fatal("expected error for invalid URL")
		}
		for _, rawURL := range []string{"https://example.invalid", "https://example.invalid/"} {
			got, err := getFileName(reqNoMeta, manifest.DependencySource{SourceURL: rawURL})
			if err != nil || got != "my-tool" {
				t.Fatalf("getFileName(%s) = (%q, %v), want (my-tool, nil)", rawURL, got, err)
			}
		}

		reservedReq := manifest.DependencyRequirement{ID: "x", Kind: manifest.DependencyKindModel, Metadata: map[string]string{"fileName": ".ready"}}
		if _, err := getFileName(reservedReq, manifest.DependencySource{SourceURL: "https://example.invalid/a.bin"}); err == nil {
			t.Fatal("expected error for reserved file name")
		}
	})

	t.Run("readCachedDependency validates marker and file existence", func(t *testing.T) {
		req := manifest.DependencyRequirement{ID: "cached", Kind: manifest.DependencyKindModel}

		// Missing .ready marker.
		if _, ok := readCachedDependency(req, t.TempDir(), "abc"); ok {
			t.Fatal("expected false without .ready")
		}

		// .ready is a directory (read error).
		dirErr := t.TempDir()
		if err := os.Mkdir(filepath.Join(dirErr, readyName), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, ok := readCachedDependency(req, dirErr, "abc"); ok {
			t.Fatal("expected false when .ready is unreadable")
		}

		// .ready contains non-plain name.
		dirBadName := t.TempDir()
		if err := writeReadyMarker(t.Context(), dirBadName, "../evil", "abc"); err != nil {
			t.Fatal(err)
		}
		if _, ok := readCachedDependency(req, dirBadName, "abc"); ok {
			t.Fatal("expected false for non-plain name")
		}

		// .ready contains empty sum.
		dirNoSum := t.TempDir()
		if err := writeReadyMarker(t.Context(), dirNoSum, "model.bin", ""); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dirNoSum, "model.bin"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, ok := readCachedDependency(req, dirNoSum, ""); ok {
			t.Fatal("expected false for empty recorded sum")
		}

		// .ready valid with non-empty recorded sum, empty expected sum, and primary file present.
		dirValid := t.TempDir()
		if err := writeReadyMarker(t.Context(), dirValid, "model.bin", "deadbeef"); err != nil {
			t.Fatal(err)
		}
		primaryPath := filepath.Join(dirValid, "model.bin")
		if err := os.WriteFile(primaryPath, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		resolved, ok := readCachedDependency(req, dirValid, "")
		if !ok || resolved.PrimaryPath != primaryPath {
			t.Fatalf("readCachedDependency with empty expected sum = (%+v, %v), want true", resolved, ok)
		}

		// Mismatched expected sum.
		if _, ok := readCachedDependency(req, dirValid, "other"); ok {
			t.Fatal("expected false for mismatched sum")
		}

		// Primary file removed while .ready remains.
		if err := os.Remove(primaryPath); err != nil {
			t.Fatal(err)
		}
		if _, ok := readCachedDependency(req, dirValid, "deadbeef"); ok {
			t.Fatal("expected false when primary file is missing")
		}
	})
}

func TestFileProvisionerResolveEdgeCases(t *testing.T) {
	t.Run("Resolve returns Ready when found via machine discovery", func(t *testing.T) {
		binDir := t.TempDir()
		toolName := "mytool"
		if runtime.GOOS == windowsOS {
			toolName += ".exe"
		}
		toolPath := filepath.Join(binDir, toolName)
		if err := os.WriteFile(toolPath, []byte("bin"), 0o755); err != nil {
			t.Fatal(err)
		}

		p := newTestProvisioner(t, true)
		p.cfg.Discovery = discovery{dirs: []string{binDir}}
		req := manifest.DependencyRequirement{ID: "mytool", Kind: manifest.DependencyKindBinary}

		resolved, state, err := p.Resolve(req)
		if err != nil {
			t.Fatal(err)
		}
		if state != plugin.DependencyStateReady || resolved.PrimaryPath != toolPath {
			t.Fatalf("Resolve = (%+v, %q), want ready at %s", resolved, state, toolPath)
		}
	})

	t.Run("Resolve returns Missing with planned ID path when no source matches platform", func(t *testing.T) {
		p := newTestProvisioner(t, true)
		req := manifest.DependencyRequirement{ID: "only-other", Kind: manifest.DependencyKindModel, Version: "1"}

		resolved, state, err := p.Resolve(req)
		if err != nil {
			t.Fatal(err)
		}
		dir, err := p.getDir(req)
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(dir, "only-other")
		if state != plugin.DependencyStateMissing || resolved.PrimaryPath != want {
			t.Fatalf("Resolve = (%+v, %q), want missing at %s", resolved, state, want)
		}
	})

	t.Run("Resolve returns error when source URL is invalid", func(t *testing.T) {
		p := newTestProvisioner(t, true)
		req := manifest.DependencyRequirement{ID: "bad", Kind: manifest.DependencyKindModel, SourceURL: "://bad-url"}
		if _, _, err := p.Resolve(req); err == nil {
			t.Fatal("expected error for invalid source URL")
		}
	})
}
