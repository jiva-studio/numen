//go:build numen_debug && unix

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	accountapi "github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	computeapi "github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	numensync "github.com/jiva-studio/numen/plugins/numen-sync"
	syncapi "github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
)

// The sync plugin signs in to https://account.numen.md when no sign-in server is set. A proxy that refuses every connection keeps
// these tests off the network; a loopback address is never proxied.
func TestMain(m *testing.M) {
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		if err := os.Setenv(name, "http://127.0.0.1:9"); err != nil {
			fmt.Fprintf(os.Stderr, "setting %s: %v\n", name, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

const devPage = "http://localhost:5173"

func getHomeVariables() []string {
	return []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"}
}

// lockedBuffer is the error stream of the command, which the core and its plugins write from their own goroutines.
type lockedBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

// devCore is a run of the command: the line it wrote once serving, its input, its exit code and the rest of its
// output.
type devCore struct {
	Port               int    `json:"port"`
	Token              string `json:"token"`
	Dir                string `json:"dir"`
	SyncService        string `json:"syncService"`
	AccountService     string `json:"accountService"`
	ComputeService     string `json:"computeService"`
	ChatHistoryService string `json:"chatHistoryService"`
	TermsURL           string `json:"termsUrl"`
	PrivacyURL         string `json:"privacyUrl"`
	ComputePrivacyURL  string `json:"computePrivacyUrl"`
	SubscriptionsURL   string `json:"subscriptionsUrl"`
	AppVersion         string `json:"appVersion"`

	input  *io.PipeWriter
	exit   chan int
	rest   chan string
	errOut *lockedBuffer
}

func keepEnvironment(t *testing.T) {
	t.Helper()
	for _, named := range append(getHomeVariables(), "NUMEN_DEV_DIR", "NUMEN_DEV_SETTINGS", feedbackVariable) {
		t.Setenv(named, os.Getenv(named))
	}
	for _, named := range []string{"NUMEN_DEV_DIR", "NUMEN_DEV_SETTINGS"} {
		if err := os.Unsetenv(named); err != nil {
			t.Fatal(err)
		}
	}
}

func getClosedAddress(t *testing.T) string {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return address
}

func getSyncPluginID(t *testing.T) string {
	t.Helper()
	var manifest struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(numensync.Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	return manifest.ID
}

func writeDevSettings(t *testing.T, path string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"v": 1,
		getSyncPluginID(t): map[string]any{
			"server":              "http://" + getClosedAddress(t),
			"epochRootKey":        strings.Repeat("ab", 32),
			"syncIntervalSeconds": 1,
			"removalDelaySeconds": 1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
}

func runDev(t *testing.T, args ...string) (code int, out, errOut string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code = run(args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func startDev(t *testing.T, args ...string) *devCore {
	t.Helper()
	inputReader, input := io.Pipe()
	outputReader, output := io.Pipe()
	core := &devCore{input: input, exit: make(chan int, 1), rest: make(chan string, 1), errOut: &lockedBuffer{}}
	go func() {
		code := run(args, inputReader, output, core.errOut)
		if err := output.Close(); err != nil {
			t.Error(err)
		}
		core.exit <- code
	}()
	t.Cleanup(func() {
		if core.input != nil {
			core.stop(t)
		}
	})
	reader := bufio.NewReader(outputReader)
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("the command wrote no line: %v\n%s", err, core.errOut.String())
	}
	if err := json.Unmarshal([]byte(line), core); err != nil {
		t.Fatalf("the command wrote %q: %v", line, err)
	}
	go func() {
		rest, err := io.ReadAll(reader)
		if err != nil {
			t.Error(err)
		}
		core.rest <- string(rest)
	}()
	return core
}

func (c *devCore) stop(t *testing.T) int {
	t.Helper()
	// A connection the client dialed and never sent a request on holds Shutdown for five seconds.
	http.DefaultClient.CloseIdleConnections()
	if err := c.input.Close(); err != nil {
		t.Fatal(err)
	}
	c.input = nil
	select {
	case code := <-c.exit:
		return code
	case <-time.After(30 * time.Second):
		t.Fatalf("the command did not stop after its input closed\n%s", c.errOut.String())
		return 0
	}
}

// answer is a response of the core, read whole.
type answer struct {
	status int
	header http.Header
	body   []byte
}

func (c *devCore) send(t *testing.T, method, path, origin string, body []byte, hasToken bool) answer {
	t.Helper()
	url := fmt.Sprintf("http://127.0.0.1:%d%s", c.Port, path)
	req, err := http.NewRequestWithContext(t.Context(), method, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if method == http.MethodOptions {
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	}
	if hasToken {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() {
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	read, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return answer{status: res.StatusCode, header: res.Header, body: read}
}

func (c *devCore) ask(t *testing.T, path string, body any) map[string]any {
	t.Helper()
	text, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	res := c.send(t, http.MethodPost, path, devPage, text, true)
	if res.status != http.StatusOK {
		t.Fatalf("%s answered %d: %s", path, res.status, res.body)
	}
	var target map[string]any
	if err := json.Unmarshal(res.body, &target); err != nil {
		t.Fatalf("%s answered %q: %v", path, res.body, err)
	}
	return target
}

func asMap(t *testing.T, value any) map[string]any {
	t.Helper()
	object, isObject := value.(map[string]any)
	if !isObject {
		t.Fatalf("%v is %T, want a JSON object", value, value)
	}
	return object
}

func getAccountFingerprint(t *testing.T, identity any) string {
	t.Helper()
	fingerprint, isString := asMap(t, identity)["accountFingerprint"].(string)
	if !isString || fingerprint == "" {
		t.Fatalf("the identity %v has no account fingerprint", identity)
	}
	return fingerprint
}

func createIdentity(t *testing.T, core *devCore) map[string]any {
	t.Helper()
	words := core.ask(t, numenv1connect.IdentityServiceGenerateRecoveryWordsProcedure, map[string]any{})["words"]
	created := core.ask(t, numenv1connect.IdentityServiceCreateIdentityProcedure, map[string]any{"words": words})
	if code, hasError := created["error"]; hasError {
		t.Fatalf("CreateIdentity answered %v: %v", code, created["detail"])
	}
	return asMap(t, created["identity"])
}

func TestDevCoreAllowsOnlyTheDevPageOrigin(t *testing.T) {
	keepEnvironment(t)
	dir := t.TempDir()
	settings := filepath.Join(t.TempDir(), "numen.json")
	writeDevSettings(t, settings)
	core := startDev(t, "-dir", dir, "-settings", settings)

	for _, origin := range []string{devPage, "http://localhost", "https://a-page-somebody-opened.example"} {
		for _, method := range []string{http.MethodOptions, http.MethodPost} {
			res := core.send(t, method, numenv1connect.NoteServiceCreateNoteProcedure, origin, []byte(`{"title":"Anemone"}`), true)
			got := res.header.Get("Access-Control-Allow-Origin")
			if origin == devPage && got != devPage {
				t.Errorf("a %s from the dev page is allowed %q, want %q", method, got, devPage)
			}
			if origin != devPage && got == origin {
				t.Errorf("a %s from %s is allowed its origin", method, origin)
			}
		}
	}
}

func TestDevCoreAnswersOnlyARequestWithTheToken(t *testing.T) {
	keepEnvironment(t)
	dir := t.TempDir()
	settings := filepath.Join(t.TempDir(), "numen.json")
	writeDevSettings(t, settings)
	const otherPage = "http://localhost:4173"
	core := startDev(t, "-dir", dir, "-settings", settings, "-origin", otherPage)

	if core.ChatHistoryService != chatapi.Service {
		t.Fatalf("the command wrote chat history service %q, want %q", core.ChatHistoryService, chatapi.Service)
	}
	if core.Port <= 0 || core.Token == "" || core.Dir != dir || core.SyncService != syncapi.Service ||
		core.AccountService != accountapi.Service || core.ComputeService != computeapi.Service || core.TermsURL == "" || core.PrivacyURL == "" || core.SubscriptionsURL == "" {
		t.Fatalf("the command wrote port %d, token %q, dir %q, sync service %q, account service %q, compute service %q; want a port, a token, %q, %q, %q and %q",
			core.Port, core.Token, core.Dir, core.SyncService, core.AccountService, core.ComputeService, dir, syncapi.Service, accountapi.Service, computeapi.Service)
	}
	refused := core.send(t, http.MethodPost, numenv1connect.NoteServiceCreateNoteProcedure, otherPage, []byte(`{"title":"Anemone"}`), false)
	if refused.status != http.StatusUnauthorized {
		t.Errorf("CreateNote without the token answered %d, want %d", refused.status, http.StatusUnauthorized)
	}
	answered := core.send(t, http.MethodPost, numenv1connect.NoteServiceCreateNoteProcedure, otherPage, []byte(`{"title":"Anemone"}`), true)
	if answered.status != http.StatusOK {
		t.Errorf("CreateNote with the token answered %d: %s", answered.status, answered.body)
	}
	if got := answered.header.Get("Access-Control-Allow-Origin"); got != otherPage {
		t.Errorf("the page set by -origin is allowed %q, want %q", got, otherPage)
	}
}

func TestDevCoreStopsWhenItsInputCloses(t *testing.T) {
	keepEnvironment(t)
	dir := t.TempDir()
	settings := filepath.Join(t.TempDir(), "numen.json")
	writeDevSettings(t, settings)
	core := startDev(t, "-dir", dir, "-settings", settings)
	port := core.Port

	if code := core.stop(t); code != 0 {
		t.Errorf("the command exited with %d, want 0\n%s", code, core.errOut.String())
	}
	if rest := <-core.rest; rest != "" {
		t.Errorf("after the first line the command wrote %q to its output", rest)
	}
	var dialer net.Dialer
	connection, err := dialer.DialContext(t.Context(), "tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err == nil {
		if closeErr := connection.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatalf("port %d accepts connections after the command stopped", port)
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		t.Errorf("connecting to port %d after the stop failed with %v, want a refused connection", port, err)
	}
}

func TestDevCoreWithoutSettingsFileExitsWithAnExample(t *testing.T) {
	keepEnvironment(t)
	dir := t.TempDir()
	settings := filepath.Join(dir, "numen.json")

	code, out, errOut := runDev(t, "-dir", dir)

	if code != 2 {
		t.Errorf("the command exited with %d, want 2", code)
	}
	if !strings.Contains(errOut, settings) {
		t.Errorf("the message %q does not name %s", errOut, settings)
	}
	if !strings.Contains(errOut, getSyncPluginID(t)) || !strings.Contains(errOut, "epochRootKey") {
		t.Errorf("the message %q carries no example body for the sync plugin", errOut)
	}
	if out != "" {
		t.Errorf("the command wrote %q to its output, want nothing", out)
	}
	if _, err := os.Stat(settings); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the command created %s: %v", settings, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vault")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the command opened a vault in %s without settings: %v", dir, err)
	}
}

func TestDevCoreFolderDefaultsToTheUserCacheFolder(t *testing.T) {
	keepEnvironment(t)
	home := t.TempDir()
	for _, named := range getHomeVariables() {
		t.Setenv(named, home)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(cache, "numen", "mobile-dev", "numen.json")

	code, _, errOut := runDev(t)

	if code != 2 || !strings.Contains(errOut, want) {
		t.Errorf("without a folder the command exited with %d and %q, want 2 and the settings file %s", code, errOut, want)
	}
}

func TestDevCoreReadsFolderAndSettingsFromFlagsBeforeTheEnvironment(t *testing.T) {
	fromEnvironment := t.TempDir()
	fromFlag := t.TempDir()
	for _, tc := range []struct {
		name        string
		environment map[string]string
		args        []string
		want        string
	}{
		{"folder from the environment", map[string]string{"NUMEN_DEV_DIR": fromEnvironment}, nil, filepath.Join(fromEnvironment, "numen.json")},
		{"folder from the flag", map[string]string{"NUMEN_DEV_DIR": fromEnvironment}, []string{"-dir", fromFlag}, filepath.Join(fromFlag, "numen.json")},
		{
			"settings from the environment",
			map[string]string{"NUMEN_DEV_DIR": fromFlag, "NUMEN_DEV_SETTINGS": filepath.Join(fromEnvironment, "phone.json")},
			nil,
			filepath.Join(fromEnvironment, "phone.json"),
		},
		{
			"settings from the flag",
			map[string]string{"NUMEN_DEV_SETTINGS": filepath.Join(fromEnvironment, "phone.json")},
			[]string{"-dir", fromFlag, "-settings", filepath.Join(fromFlag, "phone.json")},
			filepath.Join(fromFlag, "phone.json"),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keepEnvironment(t)
			for named, value := range tc.environment {
				t.Setenv(named, value)
			}

			code, _, errOut := runDev(t, tc.args...)

			if code != 2 || !strings.Contains(errOut, tc.want) {
				t.Errorf("the command exited with %d and %q, want 2 and the settings file %s", code, errOut, tc.want)
			}
		})
	}
}

func TestDevCoreWritesEveryFileInItsFolder(t *testing.T) {
	keepEnvironment(t)
	elsewhere := t.TempDir()
	for _, named := range getHomeVariables() {
		t.Setenv(named, elsewhere)
	}
	dir := t.TempDir()
	settings := filepath.Join(t.TempDir(), "numen.json")
	writeDevSettings(t, settings)
	core := startDev(t, "-dir", dir, "-settings", settings)
	createIdentity(t, core)

	for _, named := range getHomeVariables() {
		if got := os.Getenv(named); got != dir {
			t.Errorf("%s = %q, want %q", named, got, dir)
		}
	}
	for _, name := range []string{"vault", "index.db", "vaults.json", "dev-keys.json", filepath.Join("identity", "chain.bin")} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s is not in the folder of the command: %v", name, err)
		}
	}
	if code := core.stop(t); code != 0 {
		t.Errorf("the command exited with %d, want 0", code)
	}
	written, err := os.ReadDir(elsewhere)
	if err != nil {
		t.Fatal(err)
	}
	if len(written) != 0 {
		t.Errorf("the command wrote %v outside its folder", written)
	}
}

func TestDevCoreKeepsTheIdentityAcrossRestarts(t *testing.T) {
	keepEnvironment(t)
	dir := t.TempDir()
	writeDevSettings(t, filepath.Join(dir, "numen.json"))
	hostname, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}

	first := startDev(t, "-dir", dir)
	identity := createIdentity(t, first)
	account := getAccountFingerprint(t, identity)
	if got, want := identity["deviceName"], hostname+" (dev)"; got != want {
		t.Errorf("the identity names the device %v, want %q", got, want)
	}
	if code := first.stop(t); code != 0 {
		t.Fatalf("the command exited with %d, want 0\n%s", code, first.errOut.String())
	}

	again := startDev(t, "-dir", dir)
	found, hasIdentity := again.ask(t, numenv1connect.IdentityServiceGetIdentityProcedure, map[string]any{})["identity"]
	if !hasIdentity {
		t.Fatal("after a restart the core has no identity")
	}
	if got := getAccountFingerprint(t, found); got != account {
		t.Errorf("after a restart the identity is %q, want %q", got, account)
	}
}
