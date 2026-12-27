//go:build unix

package core

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

func setUmask(t *testing.T, mask int) {
	t.Helper()
	previous := syscall.Umask(mask)
	t.Cleanup(func() { syscall.Umask(previous) })
}

func TestStart_WhenAlreadyRunning_ReturnsAssignedPort(t *testing.T) {
	core := NewCore()
	first := startIn(t, core, t.TempDir())
	if got := core.running.server.ReadHeaderTimeout; got != 10*time.Second {
		t.Errorf("server.ReadHeaderTimeout = %v, want 10s", got)
	}
	second, err := core.Start(t.TempDir())
	if err != nil {
		t.Fatalf("starting again: %v", err)
	}
	if second != first {
		t.Errorf("started again on %d, want the port %d it already has", second, first)
	}
	if got := core.Port(); got != first {
		t.Errorf("Port() = %d, want %d", got, first)
	}
	core.running.isDown.Store(true)
	if got := core.Token(); got != "" {
		t.Errorf("Token() when isDown = %q, want empty", got)
	}
	core.running.isDown.Store(false)
}

func TestStartPointsEveryFolderLookupAtTheFolderItWasGiven(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	startIn(t, core, dir)
	for _, named := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if got := os.Getenv(named); got != dir {
			t.Errorf("%s = %q, want %q", named, got, dir)
		}
	}
}

func TestStart_ReturnsSetenvError(t *testing.T) {
	core := NewCore()
	keepEnvironment(t)
	port, err := core.Start("a\x00folder")
	var sysErr *os.SyscallError
	if !errors.As(err, &sysErr) || sysErr.Syscall != "setenv" || port != 0 {
		t.Fatalf("Start answered %d, %v, want 0 and the error of setting the environment", port, err)
	}
	if core.Port() != 0 {
		t.Errorf("a start that failed listens on %d", core.Port())
	}
}

func TestStartAnswersTheErrorOfAFolderItCannotMakeAVaultIn(t *testing.T) {
	core := NewCore()
	keepEnvironment(t)
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	port, err := core.Start(file)
	var failed *fs.PathError
	if !errors.As(err, &failed) || failed.Op != "mkdir" || port != 0 {
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
		t.Fatalf("Start answered %d, %v for a folder that is a file, want 0 and the error of making the vault folder", port, err)
	}
}

func TestStartCreatesAnEmptyVaultFolderReadableByEveryone(t *testing.T) {
	core := NewCore()
	setUmask(t, 0)
	dir := t.TempDir()
	startIn(t, core, dir)
	root := filepath.Join(dir, "vault")
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o755 {
		t.Errorf("the vault folder is %v, want 0755", got)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".md") {
			t.Errorf("the vault folder holds the note %s after the start, want no notes", entry.Name())
		}
	}
}

func checkNoIndexOpened(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "index.db")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a start that failed before the index was opened left it behind: %v", err)
	}
}

func TestStartAnswersTheErrorOfAVaultFolderItCannotRead(t *testing.T) {
	core := NewCore()
	if os.Geteuid() == 0 {
		t.Skip("a superuser reads any folder")
	}
	keepEnvironment(t)
	dir := t.TempDir()
	root := filepath.Join(dir, "vault")
	if err := os.Mkdir(root, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(root, 0o700); err != nil {
			t.Error(err)
		}
	})
	port, err := core.Start(dir)
	var failed *fs.PathError
	if !errors.As(err, &failed) || failed.Op != "open" || !errors.Is(err, fs.ErrPermission) || port != 0 {
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
		t.Fatalf("Start answered %d, %v for a vault folder it cannot read, want 0 and the error of reading it", port, err)
	}
	checkNoIndexOpened(t, dir)
}

func TestStartAnswersTheErrorOfAVaultListItCannotRead(t *testing.T) {
	core := NewCore()
	keepEnvironment(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "vaults.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	port, err := core.Start(dir)
	var failed *json.SyntaxError
	if !errors.As(err, &failed) || port != 0 {
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
		t.Fatalf("Start answered %d, %v for a vault list that is not JSON, want 0 and the error of reading it", port, err)
	}
	checkNoIndexOpened(t, dir)
	if core.Port() != 0 {
		t.Errorf("a start that failed listens on %d", core.Port())
	}
}

func TestStartAnswersTheErrorOfAnIndexItCannotOpen(t *testing.T) {
	core := NewCore()
	keepEnvironment(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "index.db"), 0o755); err != nil {
		t.Fatal(err)
	}
	port, err := core.Start(dir)
	if err == nil || !strings.Contains(err.Error(), "unable to open database file") || port != 0 {
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
		t.Fatalf("Start answered %d, %v for an index that is a folder, want 0 and the error of opening it", port, err)
	}
}

func TestStart_ThemesFolderCreationFailure_LogsAndStarts(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "themes"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	read := captureStderr(t)
	startIn(t, core, dir)
	if response := read(); !strings.Contains(response, "themes:") {
		t.Errorf("nothing said the themes folder could not be made: %q", response)
	}
}

func TestStart_ThemesFolderExists_NoThemesErrorLogged(t *testing.T) {
	core := NewCore()
	read := captureStderr(t)
	startIn(t, core, t.TempDir())
	if response := read(); strings.Contains(response, "themes:") {
		t.Errorf("themes were complained of: %q", response)
	}
}

func TestStart_InstallsThemesForWindow(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	core.mu.Lock()
	defer core.mu.Unlock()
	if core.running.opened.GetThemes() == nil {
		t.Error("the installation holds no themes")
	}
}

func countOpenFiles() int {
	for fd := range 4096 {
		if _, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_GETFD, 0); errno != 0 {
			return fd
		}
	}
	return 4096
}

func TestStart_SocketError_FailsAndCleansUp(t *testing.T) {
	core := NewCore()
	keepEnvironment(t)
	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_NOFILE, &before); err != nil {
		t.Skipf("the open files limit cannot be read: %v", err)
	}
	restore := func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &before); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(restore)
	for extra := range 200 {
		dir := t.TempDir()
		limit := before
		limit.Cur = checkedint.ClampUint64(countOpenFiles() + extra)
		if err := syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit); err != nil {
			t.Skipf("the open files limit cannot be lowered: %v", err)
		}
		port, err := core.Start(dir)
		restore()
		if err == nil {
			if err := core.Stop(); err != nil {
				t.Error(err)
			}
			t.Fatalf("Start answered %d with %d files to spare, and was never denied a socket", port, extra)
		}
		var failed *net.OpError
		if !errors.As(err, &failed) || failed.Op != "listen" {
			continue
		}
		if !errors.Is(err, syscall.EMFILE) || port != 0 {
			t.Fatalf("Start answered %d, %v, want 0 and the error of listening", port, err)
		}
		if core.Port() != 0 {
			t.Errorf("a start that failed listens on %d", core.Port())
		}
		return
	}
	t.Fatal("no limit on open files left Start failed at the socket alone")
}

func TestThePhoneKeepsAtMostAHundredMebibytesOfVaultHistory(t *testing.T) {
	if got := makeConfig(t.TempDir()).HistorySize; got != 100*1024*1024 {
		t.Errorf("the phone keeps %d bytes of vault history, want 100 MiB", got)
	}
}
