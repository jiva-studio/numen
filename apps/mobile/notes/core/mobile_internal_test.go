//go:build unix

package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
	"unsafe"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	accountapi "github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	computeapi "github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	syncapi "github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
)

func startIn(t *testing.T, core *Core, dir string) int {
	t.Helper()
	keepEnvironment(t)
	port, err := core.Start(dir)
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	t.Cleanup(func() {
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
	})
	return port
}

func keepEnvironment(t *testing.T) {
	t.Helper()
	for _, named := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(named, os.Getenv(named))
	}
}

func captureStderr(t *testing.T) func() string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = writer
	var collected bytes.Buffer
	isDone := make(chan struct{})
	go func() {
		if _, err := io.Copy(&collected, reader); err != nil {
			t.Error(err)
		}
		close(isDone)
	}()
	return func() string {
		os.Stderr = previous
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
		<-isDone
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
		return collected.String()
	}
}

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

func TestStopWithNothingRunningDoesNothing(t *testing.T) {
	core := NewCore()
	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
}

func TestStopEndsTheServerAndFreesTheCoreToStartAgain(t *testing.T) {
	core := NewCore()
	read := captureStderr(t)
	dir := t.TempDir()
	port := startIn(t, core, dir)
	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	if got := core.Port(); got != 0 {
		t.Errorf("Port() = %d after stopping", got)
	}
	if conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(t.Context(), "tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
		t.Errorf("port %d still answers after stopping", port)
	}
	again, err := core.Start(dir)
	if err != nil {
		t.Fatalf("starting after stopping: %v", err)
	}
	if again == 0 || core.Port() != again {
		t.Errorf("started again on %d with core.Port() = %d", again, core.Port())
	}
	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	// Stop returns once the serve has ended, and a server Stop shut down ends with http.ErrServerClosed, which
	// reports no failure.
	if failure := getFailureLines(read()); len(failure) > 0 {
		t.Errorf("stopping was reported as a failure: %q", failure)
	}
}

func getFailureLines(output string) []string {
	var failure []string
	for line := range strings.SplitSeq(output, "\n") {
		if strings.HasPrefix(line, "numen:") && !isProgressLine(line) {
			failure = append(failure, line)
		}
	}
	return failure
}

func isProgressLine(line string) bool {
	count, found := strings.CutPrefix(line, "numen: ")
	if !found {
		return false
	}
	digits, found := strings.CutSuffix(count, " notes")
	if !found || digits == "" {
		return false
	}
	return strings.Trim(digits, "0123456789") == ""
}

func TestPortIsZeroOnceTheServerEndedOnItsOwn(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	core.mu.Lock()
	core.running.isDown.Store(true)
	core.mu.Unlock()
	if got := core.Port(); got != 0 {
		t.Errorf("Port() = %d for a server that ended", got)
	}
}

func TestRegisterVault_RegistersVaultAtResolvedPath(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	cfg := makeConfig(dir)
	res := makeResources(io.Discard)

	filed, err := registerVault(cfg, res, link)
	if err != nil {
		t.Fatal(err)
	}
	if filed != resolved {
		t.Errorf("filed under %q, want %q", filed, resolved)
	}
	again, err := registerVault(cfg, res, target)
	if err != nil {
		t.Fatal(err)
	}
	if again != filed {
		t.Errorf("registering the same vault again filed it under %q, want %q", again, filed)
	}
}

func TestRegisterVaultFindsVaultWhenGivenSymlinkToExistingVault(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	cfg := makeConfig(dir)
	res := makeResources(io.Discard)

	first, err := registerVault(cfg, res, target)
	if err != nil {
		t.Fatal(err)
	}
	if first != resolved {
		t.Errorf("first registration filed under %q, want %q", first, resolved)
	}

	second, err := registerVault(cfg, res, link)
	if err != nil {
		t.Fatalf("registering link to existing vault failed: %v", err)
	}
	if second != resolved {
		t.Errorf("second registration filed under %q, want %q", second, resolved)
	}
}

func TestRegisterVaultAnswersTheErrorOfAListItCannotRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "vaults.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	filed, err := registerVault(makeConfig(dir), makeResources(io.Discard), dir)
	var failed *json.SyntaxError
	if !errors.As(err, &failed) || filed != "" {
		t.Errorf("registerVault answered %q, %v for a list that is not JSON, want no path and the error of reading it", filed, err)
	}
}

func TestRegisterVaultAnswersTheErrorOfAListItCannotWrite(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a superuser writes into any folder")
	}
	tempDir := t.TempDir()
	if err := os.Chmod(tempDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(tempDir, 0o700); err != nil {
			t.Error(err)
		}
	})
	filed, err := registerVault(makeConfig(tempDir), makeResources(io.Discard), t.TempDir())
	if !errors.Is(err, fs.ErrPermission) || filed != "" {
		t.Errorf("registerVault answered %q, %v for a list it cannot write, want no path and the permission error", filed, err)
	}
}

func TestAllowOriginAnswersAPreflightWithTheRulesAndNoBody(t *testing.T) {
	reached := false
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })
	res := httptest.NewRecorder()
	allowOrigin(Page, next).ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), http.MethodOptions, "/numen.v1.NoteService/CreateNote", nil))

	if res.Code != http.StatusNoContent {
		t.Errorf("a preflight was answered %d, want %d", res.Code, http.StatusNoContent)
	}
	if reached {
		t.Error("a preflight reached the service")
	}
	checkCORSHeaders(t, res.Header())
}

func TestAllowOrigin_ForwardsRequestsWithHeaders(t *testing.T) {
	reached := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached = true
		w.WriteHeader(http.StatusTeapot)
	})
	res := httptest.NewRecorder()
	allowOrigin(Page, next).ServeHTTP(res, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/numen.v1.NoteService/CreateNote", nil))

	if !reached || res.Code != http.StatusTeapot {
		t.Errorf("the ask did not reach the service: reached %v, answered %d", reached, res.Code)
	}
	checkCORSHeaders(t, res.Header())
}

func checkCORSHeaders(t *testing.T, head http.Header) {
	t.Helper()
	if got := head.Get("Access-Control-Allow-Origin"); got != Page {
		t.Errorf("Allow-Origin = %q, want %q", got, Page)
	}
	if got := head.Get("Access-Control-Allow-Methods"); got != "POST, GET, OPTIONS" {
		t.Errorf("Allow-Methods = %q", got)
	}
	if got := head.Get("Access-Control-Max-Age"); got != "86400" {
		t.Errorf("Max-Age = %q", got)
	}
	for name, wanted := range map[string][]string{
		"Access-Control-Allow-Headers": {
			"Content-Type", "Connect-Protocol-Version", "Connect-Timeout-Ms",
			"Connect-Accept-Encoding", "Connect-Content-Encoding", "X-User-Agent",
			"Numen-Vault",
		},
		"Access-Control-Expose-Headers": {
			"Connect-Content-Encoding", "Connect-Accept-Encoding",
			"Grpc-Status", "Grpc-Message", "Grpc-Status-Details-Bin",
		},
	} {
		items := map[string]bool{}
		for one := range strings.SplitSeq(head.Get(name), ", ") {
			items[one] = true
		}
		for _, one := range wanted {
			if !items[one] {
				t.Errorf("%s = %q, missing %s", name, head.Get(name), one)
			}
		}
	}
}

func checkNoIndexOpened(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "index.db")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a start that failed before the index was opened left it behind: %v", err)
	}
}

func TestStart_ErrorsOnUnreadableVaultList(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	startIn(t, core, dir)
	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	indexes, err := filepath.Glob(filepath.Join(dir, "index.db*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range indexes {
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	}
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
	if core.Port() != 0 {
		t.Errorf("a start that failed listens on %d", core.Port())
	}
	checkNoIndexOpened(t, dir)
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

func TestStop_CancelsCoreContext(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	core.mu.Lock()
	cancel := core.running.stop
	canceled := false
	core.running.stop = func() {
		canceled = true
		cancel()
	}
	core.mu.Unlock()
	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	if !canceled {
		t.Error("stopping left what the core runs under standing")
	}
}

// refusingListener is a listener that reports its close as failed, once the
// server using it is accepting on it.
type refusingListener struct {
	net.Listener
	err      error
	accepted chan struct{}
	once     *sync.Once
}

func (l refusingListener) Accept() (net.Conn, error) {
	l.once.Do(func() { close(l.accepted) })
	return l.Listener.Accept()
}

func (l refusingListener) Close() error {
	return errors.Join(l.err, l.Listener.Close())
}

func TestStopAnswersTheErrorOfAServerThatWillNotClose(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	var listenConfig net.ListenConfig
	inner, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closeErr := errors.New("the listener will not close")
	accepted := make(chan struct{})
	stubborn := &http.Server{ReadHeaderTimeout: time.Minute}
	go func() {
		if err := stubborn.Serve(refusingListener{inner, closeErr, accepted, &sync.Once{}}); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	}()
	<-accepted

	core.mu.Lock()
	live := core.running.server
	core.running.server = stubborn
	core.mu.Unlock()
	// Stop waits for the serve of the core to end, and only the server it was swapped for is shut down by Stop.
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}

	if err := core.Stop(); !errors.Is(err, closeErr) {
		t.Errorf("Stop() = %v, want the error of closing the server", err)
	}
	if core.Port() != 0 {
		t.Errorf("a core that was stopped listens on %d", core.Port())
	}
}

type refusingCloser struct {
	err error
}

func (c refusingCloser) Execute(context.Context) error { return c.err }

func TestStopAnswersTheErrorOfAWindowThatWillNotClose(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	closeErr := errors.New("the window will not close")

	core.mu.Lock()
	live := core.running.opened
	core.running.opened = editor.NewInstallation(nil, editor.Lifecycle{Close: refusingCloser{closeErr}}, nil, nil)
	core.mu.Unlock()
	t.Cleanup(func() {
		if err := live.Close(); err != nil {
			t.Error(err)
		}
	})

	if err := core.Stop(); !errors.Is(err, closeErr) {
		t.Errorf("Stop() = %v, want the error of closing the window", err)
	}
}

func TestRegisterVault_SymlinkAndTargetShareOneEntry(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	cfg := makeConfig(dir)
	res := makeResources(io.Discard)
	first, err := registerVault(cfg, res, link)
	if err != nil {
		t.Fatal(err)
	}
	second, err := registerVault(cfg, res, link)
	if err != nil {
		t.Fatalf("registering the same link again: %v", err)
	}
	if second != first {
		t.Errorf("registering the same link again filed it under %q, want %q", second, first)
	}
}

func TestRegisterVault_ErrorsOnUnreadableListBeforeFolderCheck(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "vaults.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	filed, err := registerVault(makeConfig(dir), makeResources(io.Discard), filepath.Join(dir, "missing"))
	var failed *json.SyntaxError
	if !errors.As(err, &failed) || filed != "" {
		t.Errorf("registerVault answered %q, %v for a list that is not JSON, want no path and the error of reading it", filed, err)
	}
}

func TestRegisterVault_ErrorsWithoutConfigFolder(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	filed, err := registerVault(container.Config{}, makeResources(io.Discard), t.TempDir())
	if err == nil || filed != "" {
		t.Errorf("registerVault answered %q, %v for a machine with no configuration folder, want no path and an error", filed, err)
	}
}

func getListenersOf(t *testing.T, server *http.Server) []net.Listener {
	t.Helper()
	elem := reflect.ValueOf(server).Elem()
	lockField := elem.FieldByName("mu")
	lock, isMutex := reflect.TypeAssert[*sync.Mutex](reflect.NewAt(lockField.Type(), unsafe.Pointer(lockField.UnsafeAddr())))
	if !isMutex {
		t.Fatal("the lock of the server is not a sync.Mutex")
	}
	setField := elem.FieldByName("listeners")
	target := reflect.NewAt(setField.Type(), unsafe.Pointer(setField.UnsafeAddr())).Elem()
	lock.Lock()
	defer lock.Unlock()
	var found []net.Listener
	for _, key := range target.MapKeys() {
		found = append(found, *(*net.Listener)(key.UnsafePointer()))
	}
	return found
}

func closeListenersOf(t *testing.T, server *http.Server) {
	t.Helper()
	var found []net.Listener
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for len(found) == 0 && ctx.Err() == nil {
		found = getListenersOf(t, server)
		if len(found) > 0 {
			break
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	if len(found) == 0 {
		t.Fatal("the server is accepting on no listener")
	}
	for _, one := range found {
		if err := one.Close(); err != nil {
			t.Fatalf("closing the listener: %v", err)
		}
	}
}

func TestPort_ZeroAndErrorLoggedAfterServerStopsAccepting(t *testing.T) {
	core := NewCore()
	read := captureStderr(t)
	startIn(t, core, t.TempDir())
	core.mu.Lock()
	server := core.running.server
	core.mu.Unlock()
	closeListenersOf(t, server)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for core.Port() != 0 && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	if got := core.Port(); got != 0 {
		t.Errorf("Port() = %d for a server that stopped accepting", got)
	}
	if err := core.Stop(); err != nil {
		t.Logf("Stop() = %v", err)
	}
	if response := read(); !strings.Contains(response, "numen: accept") {
		t.Errorf("nothing said the server stopped accepting: %q", response)
	}
}

func TestStartRestartsAServerThatStopped(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	startIn(t, core, dir)
	firstToken := core.Token()

	core.mu.Lock()
	server := core.running.server
	cancel := core.running.stop
	wasCanceled := false
	core.running.stop = func() {
		wasCanceled = true
		cancel()
	}
	core.mu.Unlock()
	closeListenersOf(t, server)

	ctx, cancelWait := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelWait()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for core.Port() != 0 && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	if got := core.Port(); got != 0 {
		t.Fatalf("Port() = %d for a server that stopped accepting", got)
	}

	port, err := core.Start(dir)
	if err != nil {
		t.Fatalf("Start() after server stopped: %v", err)
	}
	if !wasCanceled {
		t.Error("restarting did not cancel the previous server context")
	}
	if port == 0 || core.Port() != port {
		t.Fatalf("Start() = %d with Port() = %d, want a listening port", port, core.Port())
	}
	if token := core.Token(); token == "" || token == firstToken {
		t.Fatalf("Token() = %q, want a new non-empty token", token)
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/numen.v1.FileService/ListFiles", port)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(`{"folder":""}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+core.Token())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request to restarted server failed: %v", err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Errorf("restarted server answered %s, want 200 OK", res.Status)
	}
}

func TestStartRestartsAServerWhosePortRefusesConnections(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	startIn(t, core, dir)
	firstToken := core.Token()

	// The serve has not noticed yet that the phone took its socket: the core still names a port, and nothing takes a
	// connection there.
	var listenConfig net.ListenConfig
	freed, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr, ok := freed.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listening on %s, which is no TCP address", freed.Addr())
	}
	deadPort := addr.Port
	if err := freed.Close(); err != nil {
		t.Fatal(err)
	}
	core.mu.Lock()
	core.running.port = deadPort
	core.mu.Unlock()

	port, err := core.Start(dir)
	if err != nil {
		t.Fatalf("Start() with a port that takes no connection: %v", err)
	}
	if port == deadPort {
		t.Fatalf("Start() = %d, the port that takes no connection", port)
	}
	if token := core.Token(); token == firstToken {
		t.Errorf("Token() = %q, want the token of the new server", token)
	}
	if !isAccepting(port) {
		t.Errorf("port %d of the new server takes no connection", port)
	}
}

func TestStop_DrainsInFlightRequestBeforeClosing(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())

	started := make(chan struct{})
	release := make(chan struct{})
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	draining := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(started)
			<-release
			w.WriteHeader(http.StatusOK)
			if _, writeErr := w.Write([]byte("drained")); writeErr != nil {
				t.Errorf("write response: %v", writeErr)
			}
		}),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- draining.Serve(listener) }()

	core.mu.Lock()
	live := core.running.server
	core.running.server = draining
	core.mu.Unlock()
	// Stop waits for the serve of the core to end, and only the server it was swapped for is shut down by Stop.
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}

	type responseResult struct {
		status int
		body   string
		err    error
	}
	reqDone := make(chan responseResult, 1)
	go func() {
		req, reqErr := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)
		if reqErr != nil {
			reqDone <- responseResult{err: reqErr}
			return
		}
		res, doErr := http.DefaultClient.Do(req)
		if doErr != nil {
			reqDone <- responseResult{err: doErr}
			return
		}
		body, readErr := io.ReadAll(res.Body)
		closeErr := res.Body.Close()
		reqDone <- responseResult{status: res.StatusCode, body: string(body), err: errors.Join(readErr, closeErr)}
	}()

	<-started

	stopDone := make(chan error, 1)
	go func() { stopDone <- core.Stop() }()

	// Shutdown closes the listener before waiting for active requests to finish.
	dialCtx, cancelDial := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelDial()
	dialer := &net.Dialer{Timeout: 50 * time.Millisecond}
	for dialCtx.Err() == nil {
		conn, dialErr := dialer.DialContext(dialCtx, "tcp", listener.Addr().String())
		if dialErr != nil {
			break
		}
		if closeErr := conn.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}

	close(release)

	if err := <-stopDone; err != nil {
		t.Fatalf("Stop() = %v, want nil", err)
	}
	result := <-reqDone
	if result.err != nil {
		t.Fatalf("in-flight request failed: %v", result.err)
	}
	if result.status != http.StatusOK || result.body != "drained" {
		t.Errorf("in-flight response = (%d, %q), want (200, \"drained\")", result.status, result.body)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("Serve() = %v, want http.ErrServerClosed", err)
	}
}

func TestShutdownServer_FallsBackToCloseWhenContextExpires(t *testing.T) {
	started := make(chan struct{})
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stuck := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			close(started)
			<-block
		}),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- stuck.Serve(listener) }()

	reqErr := make(chan error, 1)
	go func() {
		req, buildErr := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+listener.Addr().String(), nil)
		if buildErr != nil {
			reqErr <- buildErr
			return
		}
		res, doErr := http.DefaultClient.Do(req)
		if doErr != nil {
			reqErr <- doErr
			return
		}
		reqErr <- res.Body.Close()
	}()

	<-started

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := shutdownServer(ctx, stuck); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("shutdownServer() = %v, want context.DeadlineExceeded", err)
	}
	if err := <-reqErr; err == nil {
		t.Error("in-flight request succeeded after shutdown timeout, want forced close error")
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("Serve() = %v, want http.ErrServerClosed", err)
	}
}

func TestStop_CancelsWatchStreamWithoutTimingOut(t *testing.T) {
	core := NewCore()
	port := startIn(t, core, t.TempDir())

	client := numenv1connect.NewVaultServiceClient(
		http.DefaultClient,
		fmt.Sprintf("http://127.0.0.1:%d", port),
	)
	req := connect.NewRequest(&v1.WatchVaultChangesRequest{})
	req.Header().Set("Authorization", "Bearer "+core.Token())
	stream, err := client.WatchVaultChanges(t.Context(), req)
	if err != nil {
		t.Fatalf("WatchVaultChanges: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := stream.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if !stream.Receive() {
		t.Fatalf("WatchVaultChanges closed before initial message: %v", stream.Err())
	}

	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() with open WatchVaultChanges stream = %v, want nil", err)
	}
	if stream.Receive() {
		t.Error("WatchVaultChanges remained open after Stop()")
	}
}

type blockingConnectionCallHandler struct {
	numenv1connect.UnimplementedConnectionCallServiceHandler
}

func (blockingConnectionCallHandler) Call(
	ctx context.Context,
	_ *connect.Request[v1.ConnectionCallServiceCallRequest],
	stream *connect.ServerStream[v1.ConnectionCallServiceCallResponse],
) error {
	if err := stream.Send(&v1.ConnectionCallServiceCallResponse{}); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestStop_CancelsConnectionCallStreamWithoutTimingOut(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewConnectionCallServiceHandler(blockingConnectionCallHandler{}))
	streams := &streamCanceler{}
	streamServer := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler:           withStreamCancel(streams, mux),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- streamServer.Serve(listener) }()

	core.mu.Lock()
	live := core.running.server
	core.running.server = streamServer
	core.running.streams = streams
	core.mu.Unlock()
	// Stop waits for the serve of the core to end, and only the server it was swapped for is shut down by Stop.
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}

	client := numenv1connect.NewConnectionCallServiceClient(
		http.DefaultClient,
		"http://"+listener.Addr().String(),
	)
	stream, err := client.Call(t.Context(), connect.NewRequest(&v1.ConnectionCallServiceCallRequest{}))
	if err != nil {
		t.Fatalf("ConnectionCallService.Call: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := stream.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if !stream.Receive() {
		t.Fatalf("ConnectionCallService.Call closed before initial message: %v", stream.Err())
	}

	stopDone := make(chan error, 1)
	go func() {
		stopDone <- core.Stop()
	}()
	timer := time.NewTimer(shutdownTimeout / 2)
	defer timer.Stop()
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Stop() with open ConnectionCallService.Call stream = %v, want nil", err)
		}
	case <-timer.C:
		t.Fatalf("Stop() did not finish within %v", shutdownTimeout/2)
	}
	if stream.Receive() {
		t.Error("ConnectionCallService.Call remained open after Stop()")
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("Serve() = %v, want http.ErrServerClosed", err)
	}
}

func TestStreamThatArrivesAfterStopIsCanceledAtOnce(t *testing.T) {
	streams := &streamCanceler{}
	streams.cancelAll()
	var streamErr error
	handler := withStreamCancel(streams, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		streamErr = r.Context().Err()
	}))

	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, numenv1connect.VaultServiceWatchVaultChangesProcedure, http.NoBody)
	handler.ServeHTTP(httptest.NewRecorder(), request)

	if !errors.Is(streamErr, context.Canceled) {
		t.Errorf("context of a stream that arrived after Stop = %v, want %v", streamErr, context.Canceled)
	}
}

func TestIsStreamingRequest_ClassifiesByConnectMethodKind(t *testing.T) {
	cases := []struct {
		name        string
		path        string
		contentType string
		want        bool
	}{
		{
			name:        "watch server stream",
			path:        numenv1connect.VaultServiceWatchVaultChangesProcedure,
			contentType: "application/grpc",
			want:        true,
		},
		{
			name:        "connection call server stream",
			path:        numenv1connect.ConnectionCallServiceCallProcedure,
			contentType: "application/grpc",
			want:        true,
		},
		{
			name:        "provider call server stream",
			path:        numenv1connect.ProviderServiceCallProcedure,
			contentType: "application/grpc",
			want:        true,
		},
		{
			name:        "host queue enqueue work stream",
			path:        numenv1connect.HostQueueServiceEnqueueWorkProcedure,
			contentType: "application/grpc",
			want:        true,
		},
		{
			name:        "known unary rpc stays unary",
			path:        numenv1connect.NoteServiceCreateNoteProcedure,
			contentType: "application/connect+proto",
			want:        false,
		},
		{
			name:        "connection call unary rpc stays unary",
			path:        numenv1connect.ConnectionCallServiceListRowsProcedure,
			contentType: "application/json",
			want:        false,
		},
		{
			name:        "unregistered connect streaming request",
			path:        "/custom.v1.PluginService/StreamEvents",
			contentType: "application/connect+proto",
			want:        true,
		},
		{
			name:        "unregistered unary request",
			path:        "/custom.v1.PluginService/GetItem",
			contentType: "application/json",
			want:        false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://127.0.0.1"+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			if got := isStreamingRequest(req); got != tc.want {
				t.Errorf("isStreamingRequest(%q, %q) = %v, want %v", tc.path, tc.contentType, got, tc.want)
			}
		})
	}
}

func TestStart_WiresPluginLifecyclesForSuspendAndResume(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())

	core.mu.Lock()
	lifecycles := core.running.lifecycles
	core.mu.Unlock()
	if len(lifecycles) != 1 || lifecycles[0].service != syncapi.Service {
		t.Fatalf("running.lifecycles = %+v, want one call for %s", lifecycles, syncapi.Service)
	}

	// Without an identity the sync plugin does not start, so it has nothing to suspend or resume.
	for name, call := range map[string]func() error{"Suspend": core.Suspend, "Resume": core.Resume} {
		if err := call(); err != nil {
			t.Errorf("%s() with no identity = %v, want nil", name, err)
		}
	}
}

func TestGetServiceName_ReturnsTheServiceOfThePlugin(t *testing.T) {
	want := map[string]string{
		"sync": syncapi.Service, "account": accountapi.Service, "compute": computeapi.Service,
		"chatHistory": chatapi.Service, "camera": "",
	}
	for plugin, service := range want {
		if got := NewCore().GetServiceName(plugin); got != service {
			t.Errorf("GetServiceName(%q) = %q, want %q", plugin, got, service)
		}
	}
}

func TestStart_WithIdentityDeliversSuspendAndResumeToSyncPlugin(t *testing.T) {
	core := NewCore()
	core.SetKeyVault(memoryKeys{keys: map[string]string{"identity": "record"}})
	startIn(t, core, t.TempDir())

	if err := core.Suspend(); err != nil {
		t.Fatalf("Suspend() with stored identity = %v, want nil", err)
	}
	if err := core.Resume(); err != nil {
		t.Fatalf("Resume() with stored identity = %v, want nil", err)
	}
}

func TestStartAnswersTheErrorOfClosingAServerThatEnded(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	startIn(t, core, dir)
	closeErr := errors.New("the window will not close")

	core.mu.Lock()
	live := core.running.opened
	core.running.opened = editor.NewInstallation(nil, editor.Lifecycle{Close: refusingCloser{closeErr}}, nil, nil)
	core.running.isDown.Store(true)
	core.mu.Unlock()
	t.Cleanup(func() {
		if err := live.Close(); err != nil {
			t.Error(err)
		}
	})

	if port, err := core.Start(dir); !errors.Is(err, closeErr) || port != 0 {
		t.Errorf("Start() = %d, %v, want 0 and the error of closing the window", port, err)
	}
	if got := core.Port(); got != 0 {
		t.Errorf("a start that failed listens on %d", got)
	}
}

func TestStopAnswersTheErrorOfPluginsThatWillNotStop(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	stopErr := errors.New("the plugins will not stop")

	core.mu.Lock()
	stopPlugins := core.running.stopPlugins
	core.running.stopPlugins = func(ctx context.Context) error { return errors.Join(stopErr, stopPlugins(ctx)) }
	core.mu.Unlock()

	if err := core.Stop(); !errors.Is(err, stopErr) {
		t.Errorf("Stop() = %v, want the error of stopping the plugins", err)
	}
}

func TestStopWaitsForASuspendInProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entered := make(chan struct{})
		release := make(chan struct{})
		plugin := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			close(entered)
			<-release
		})
		var isStopped atomic.Bool
		core := &Core{running: &runningCore{
			lifecycles: []lifecycleCall{{handler: plugin, service: lifecycleService}},
			server:     &http.Server{ReadHeaderTimeout: readHeaderTimeout},
			stop:       func() { isStopped.Store(true) },
			opened:     editor.NewInstallation(nil, editor.Lifecycle{Close: refusingCloser{}}, nil, nil),
			audio:      newAudioInput(),
		}}

		suspended := make(chan error, 1)
		go func() { suspended <- core.Suspend() }()
		<-entered
		stopDone := make(chan error, 1)
		go func() { stopDone <- core.Stop() }()
		synctest.Wait()
		select {
		case err := <-stopDone:
			close(release)
			t.Fatalf("Stop() = %v while a suspend was in progress, want Stop to wait", err)
		default:
		}
		if isStopped.Load() {
			t.Error("the core stopped while a suspend was in progress")
		}

		close(release)
		if err := <-suspended; err != nil {
			t.Fatalf("Suspend() = %v", err)
		}
		if err := <-stopDone; err != nil {
			t.Fatalf("Stop() = %v", err)
		}
		if !isStopped.Load() {
			t.Error("Stop returned without stopping the core")
		}
	})
}

func TestTheSyncPluginKeepsItsFilesInTheFolderOfTheCore(t *testing.T) {
	core := NewCore()
	core.SetKeyVault(memoryKeys{keys: map[string]string{"identity": "record"}})
	dir := t.TempDir()
	startIn(t, core, dir)

	if err := core.Resume(); err != nil {
		t.Fatalf("Resume() with stored identity = %v, want nil", err)
	}
	for _, root := range []string{"plugin-cache", "plugin-data"} {
		if info, err := os.Stat(filepath.Join(dir, root, "plugins")); err != nil || !info.IsDir() {
			t.Errorf("the plugin folders under %s: %v, want a folder", root, err)
		}
	}
}

// The page follows the status of Numen Sync as Server-Sent Events, which carry no connect content type. The platform
// stops the core each time Numen leaves the screen, and an open stream of events must not hold that stop.
func TestStop_CancelsAnEventStreamWithoutTimingOut(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())

	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	events := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if _, err := io.WriteString(w, "data: {}\n\n"); err != nil {
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		<-r.Context().Done()
	})
	streams := &streamCanceler{}
	streamServer := &http.Server{
		ReadHeaderTimeout: readHeaderTimeout,
		Handler:           withStreamCancel(streams, events),
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- streamServer.Serve(listener) }()

	core.mu.Lock()
	live := core.running.server
	core.running.server = streamServer
	core.running.streams = streams
	core.mu.Unlock()
	// Stop waits for the serve of the core to end, and only the server it was swapped for is shut down by Stop.
	if err := live.Close(); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+listener.Addr().String()+"/md.numen.sync/WatchStatus", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("WatchStatus: %v", err)
	}
	t.Cleanup(func() {
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
	})
	first := make([]byte, len("data: {}\n\n"))
	if _, err := io.ReadFull(res.Body, first); err != nil {
		t.Fatalf("WatchStatus closed before its first event: %v", err)
	}

	stopDone := make(chan error, 1)
	go func() {
		stopDone <- core.Stop()
	}()
	timer := time.NewTimer(shutdownTimeout / 2)
	defer timer.Stop()
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Stop() with an open event stream = %v, want nil", err)
		}
	case <-timer.C:
		t.Fatalf("Stop() did not finish within %v", shutdownTimeout/2)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("Serve() = %v, want http.ErrServerClosed", err)
	}
}

func TestThePhoneKeepsAtMostAHundredMebibytesOfVaultHistory(t *testing.T) {
	if got := makeConfig(t.TempDir()).HistorySize; got != 100*1024*1024 {
		t.Errorf("the phone keeps %d bytes of vault history, want 100 MiB", got)
	}
}

type recordingCloser struct {
	order *[]string
}

func (c recordingCloser) Execute(context.Context) error {
	*c.order = append(*c.order, "vault")
	return nil
}

// The plugins take the changes still queued for them when they stop, and a plugin such as Taxonomy reads them from
// the change feed of the vault.
func TestStopStopsThePluginsBeforeItClosesTheVault(t *testing.T) {
	var order []string
	core := &Core{running: &runningCore{
		server: &http.Server{ReadHeaderTimeout: readHeaderTimeout},
		stop:   func() {},
		opened: editor.NewInstallation(nil, editor.Lifecycle{Close: recordingCloser{order: &order}}, nil, nil),
		stopPlugins: func(context.Context) error {
			order = append(order, "plugins")
			return nil
		},
		audio: newAudioInput(),
	}}

	if err := core.Stop(); err != nil {
		t.Fatalf("Stop() = %v", err)
	}
	if !slices.Equal(order, []string{"plugins", "vault"}) {
		t.Errorf("Stop closed %v, want the plugins stopped before the vault closes", order)
	}
}
