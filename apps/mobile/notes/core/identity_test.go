package core_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// The sync plugin of the core signs in to https://account.numen.md once the phone holds an identity or a restore. A proxy
// that refuses every connection keeps these tests off the network; a loopback address is never proxied.
func TestMain(m *testing.M) {
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy"} {
		if err := os.Setenv(name, "http://127.0.0.1:9"); err != nil {
			fmt.Fprintf(os.Stderr, "setting %s: %v\n", name, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

// memoryKeyVault is the key store of the platform, in memory. The core and the sync plugin reach it from their own
// goroutines.
type memoryKeyVault struct {
	mu   sync.Mutex
	keys map[string]string
}

func newMemoryKeyVault() *memoryKeyVault { return &memoryKeyVault{keys: map[string]string{}} }

func (v *memoryKeyVault) Get(name string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.keys[name], nil
}

func (v *memoryKeyVault) Has(name string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	_, isThere := v.keys[name]
	return isThere
}

func (v *memoryKeyVault) Set(name, value string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.keys[name] = value
	return nil
}

func (v *memoryKeyVault) Delete(name string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.keys, name)
	return nil
}

func (v *memoryKeyVault) getNames() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	names := make([]string, 0, len(v.keys))
	for name := range v.keys {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// phone is a core started the way the platform starts it: with the key store of the platform and a folder of its own.
type phone struct {
	core *core.Core
	keys *memoryKeyVault
	dir  string
	port int
}

func startPhone(t *testing.T, dir string, keys *memoryKeyVault) *phone {
	t.Helper()
	core := core.NewCore()
	core.SetKeyVault(keys)
	port, err := core.Start(dir)
	if err != nil {
		t.Fatalf("starting: %v", err)
	}
	t.Cleanup(func() {
		// A connection the client dialed and never sent a request on holds Shutdown for five seconds.
		http.DefaultClient.CloseIdleConnections()
		if err := core.Stop(); err != nil {
			t.Error(err)
		}
	})
	return &phone{core: core, keys: keys, dir: dir, port: port}
}

func (p *phone) send(t *testing.T, path string, body any, hasToken bool) (int, []byte) {
	t.Helper()
	text, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d%s", p.port, path)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, bytes.NewReader(text))
	if err != nil {
		t.Fatalf("asking %s: %v", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if hasToken {
		req.Header.Set("Authorization", "Bearer "+p.core.Token())
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("asking %s: %v", path, err)
	}
	defer func() {
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	answer, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, answer
}

func (p *phone) ask(t *testing.T, path string, body any) map[string]any {
	t.Helper()
	status, answer := p.send(t, path, body, true)
	if status != http.StatusOK {
		t.Fatalf("%s answered %d: %s", path, status, answer)
	}
	var target map[string]any
	if err := json.Unmarshal(answer, &target); err != nil {
		t.Fatalf("%s answered %q: %v", path, answer, err)
	}
	return target
}

func (p *phone) generateWords(t *testing.T) []string {
	t.Helper()
	var words []string
	for _, word := range asList(t, p.ask(t, numenv1connect.IdentityServiceGenerateRecoveryWordsProcedure, map[string]any{})["words"]) {
		words = append(words, asString(t, word))
	}
	return words
}

func (p *phone) getAccountFingerprint(t *testing.T) string {
	t.Helper()
	found, hasIdentity := p.ask(t, numenv1connect.IdentityServiceGetIdentityProcedure, map[string]any{})["identity"]
	if !hasIdentity {
		return ""
	}
	return asString(t, asMap(t, found)["accountFingerprint"])
}

func TestThePhoneKeepsAnIdentityCreatedFromTheWordsItMade(t *testing.T) {
	keys := newMemoryKeyVault()
	p := startPhone(t, t.TempDir(), keys)

	if got := p.getAccountFingerprint(t); got != "" {
		t.Fatalf("a new phone has the identity %q", got)
	}
	words := p.generateWords(t)
	if len(words) != 12 {
		t.Fatalf("GenerateRecoveryWords answered %d words, want 12", len(words))
	}

	created := p.ask(t, numenv1connect.IdentityServiceCreateIdentityProcedure, map[string]any{"words": words})
	if code, hasError := created["error"]; hasError {
		t.Fatalf("CreateIdentity answered %v: %v", code, created["detail"])
	}
	account := asString(t, asMap(t, created["identity"])["accountFingerprint"])
	if account == "" {
		t.Fatalf("CreateIdentity answered %v, want an identity with an account fingerprint", created)
	}

	if got := p.getAccountFingerprint(t); got != account {
		t.Errorf("GetIdentity answers the account %q after CreateIdentity answered %q", got, account)
	}
	if info, err := os.Stat(filepath.Join(p.dir, "identity", "chain.bin")); err != nil || info.Size() == 0 {
		t.Errorf("the chain of the identity is not kept in the folder of the core: %v", err)
	}
	if !keys.Has("identity") {
		t.Errorf("the key store of the platform holds %v, want the identity", keys.getNames())
	}
}

func TestAnIdentityCreatedOnThePhoneOutlivesARestartOfTheCore(t *testing.T) {
	keys := newMemoryKeyVault()
	dir := t.TempDir()
	first := startPhone(t, dir, keys)
	created := first.ask(t, numenv1connect.IdentityServiceCreateIdentityProcedure, map[string]any{"words": first.generateWords(t)})
	account := asString(t, asMap(t, created["identity"])["accountFingerprint"])
	http.DefaultClient.CloseIdleConnections()
	if err := first.core.Stop(); err != nil {
		t.Fatalf("stopping: %v", err)
	}

	again := startPhone(t, dir, keys)

	if got := again.getAccountFingerprint(t); got != account {
		t.Errorf("after a restart GetIdentity answers the account %q, want %q", got, account)
	}
}

func TestWrongRecoveryWordsKeepNothingOnThePhone(t *testing.T) {
	keys := newMemoryKeyVault()
	p := startPhone(t, t.TempDir(), keys)
	wrong := slices.Repeat([]string{"zzzz"}, 12)

	answer := p.ask(t, numenv1connect.IdentityServiceStartRestoreProcedure, map[string]any{"words": wrong, "confirmUnmarked": true})

	if got := answer["error"]; got != "ERROR_CODE_INVALID_WORDS" {
		t.Errorf("StartRestore with 12 wrong words answered %v, want ERROR_CODE_INVALID_WORDS", answer)
	}
	if got := p.getAccountFingerprint(t); got != "" {
		t.Errorf("after wrong words the phone has the identity %q", got)
	}
	if names := keys.getNames(); len(names) != 0 {
		t.Errorf("after wrong words the key store of the platform holds %v, want nothing", names)
	}
}

func TestValidRecoveryWordsRestoreTheIdentityOnThePhoneAtOnce(t *testing.T) {
	keys := newMemoryKeyVault()
	p := startPhone(t, t.TempDir(), keys)
	words := p.generateWords(t)

	answer := p.ask(t, numenv1connect.IdentityServiceStartRestoreProcedure, map[string]any{"words": words, "confirmUnmarked": true})

	if code, hasError := answer["error"]; hasError {
		t.Fatalf("StartRestore with valid words answered %v: %v", code, answer["detail"])
	}
	if read := p.ask(t, numenv1connect.IdentityServiceGetIdentityProcedure, map[string]any{}); read["identity"] == nil {
		t.Errorf("GetIdentity after the restore answered %v, want the restored identity", read)
	}
	if !keys.Has("pending-restore") {
		t.Errorf("the key store of the platform holds %v, want the join of the restore kept", keys.getNames())
	}
}

func TestTheIdentityCallsOfThePageAnswerOnlyWithTheToken(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	phoneIdentityCalls := []string{
		numenv1connect.IdentityServiceGetIdentityProcedure,
		numenv1connect.IdentityServiceGenerateRecoveryWordsProcedure,
		numenv1connect.IdentityServiceCreateIdentityProcedure,
		numenv1connect.IdentityServiceStartRestoreProcedure,
		numenv1connect.IdentityServiceGetRecoveryWordsProcedure,
		numenv1connect.IdentityServiceConfirmRecoveryWordsProcedure,
		numenv1connect.IdentityServiceStartLinkProcedure,
		numenv1connect.IdentityServiceGetLinkProcedure,
		numenv1connect.IdentityServiceDecideLinkProcedure,
		numenv1connect.IdentityServiceConfirmJoinProcedure,
		numenv1connect.IdentityServiceCancelLinkProcedure,
		numenv1connect.IdentityServiceListDevicesProcedure,
		numenv1connect.IdentityServiceRevokeDeviceProcedure,
		numenv1connect.IdentityServiceDeleteIdentityProcedure,
	}

	for _, path := range phoneIdentityCalls {
		if status, answer := p.send(t, path, map[string]any{}, false); status != http.StatusUnauthorized {
			t.Errorf("%s without the token answered %d: %s, want %d", path, status, answer, http.StatusUnauthorized)
		}
	}
	for _, path := range []string{numenv1connect.IdentityServiceGetIdentityProcedure, numenv1connect.IdentityServiceGenerateRecoveryWordsProcedure} {
		if status, answer := p.send(t, path, map[string]any{}, true); status != http.StatusOK {
			t.Errorf("%s with the token answered %d: %s, want %d", path, status, answer, http.StatusOK)
		}
	}
}

// The kit is not served on the phone: every process on the phone can reach the socket, and the page of the phone makes
// none of these calls.
func TestTheOtherIdentityCallsAreNotServedToThePhone(t *testing.T) {
	keys := newMemoryKeyVault()
	p := startPhone(t, t.TempDir(), keys)
	created := p.ask(t, numenv1connect.IdentityServiceCreateIdentityProcedure, map[string]any{"words": p.generateWords(t)})
	if _, hasIdentity := created["identity"]; !hasIdentity {
		t.Fatalf("CreateIdentity answered %v, want an identity", created)
	}

	for _, path := range []string{
		numenv1connect.IdentityServiceSaveRecoveryKitProcedure,
		numenv1connect.IdentityServiceStartRestoreFromKitProcedure,
	} {
		for _, hasToken := range []bool{true, false} {
			if status, answer := p.send(t, path, map[string]any{}, hasToken); status != http.StatusNotFound {
				t.Errorf("%s (token: %v) answered %d: %s, want %d", path, hasToken, status, answer, http.StatusNotFound)
			}
		}
	}
	if !keys.Has("identity") {
		t.Errorf("a refused call took the identity away: the key store holds %v", keys.getNames())
	}
}

// The page reads the status of Numen Sync without starting the plugin: such a call carries Numen-Start-Plugin, and the
// WebView sends it only when the preflight allows the header.
func TestThePreflightOfThePageAllowsTheHeaderThatKeepsAPluginStopped(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())

	url := fmt.Sprintf("http://127.0.0.1:%d/md.numen.sync/WatchStatus", p.port)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", page)
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	req.Header.Set("Access-Control-Request-Headers", "authorization,content-type,numen-start-plugin")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}

	allowed := map[string]bool{}
	for name := range strings.SplitSeq(res.Header.Get("Access-Control-Allow-Headers"), ",") {
		allowed[strings.ToLower(strings.TrimSpace(name))] = true
	}
	if !allowed["numen-start-plugin"] {
		t.Errorf("the preflight allows the headers %q, want Numen-Start-Plugin among them", res.Header.Get("Access-Control-Allow-Headers"))
	}
}

func TestAPhoneWithAnIdentityStartsTheLinkOfANewDevice(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	p.ask(t, numenv1connect.IdentityServiceCreateIdentityProcedure, map[string]any{"words": p.generateWords(t)})

	started := p.ask(t, numenv1connect.IdentityServiceStartLinkProcedure, map[string]any{"role": "LINK_ROLE_HOST", "mode": "LINK_MODE_SHOW"})
	read := p.ask(t, numenv1connect.IdentityServiceGetLinkProcedure, map[string]any{})

	for name, answer := range map[string]map[string]any{"StartLink": started, "GetLink": read} {
		link, isLink := answer["link"].(map[string]any)
		if !isLink || link["role"] != "LINK_ROLE_HOST" || link["accountFingerprint"] != p.getAccountFingerprint(t) {
			t.Errorf("%s answered %v, want the link of the host for the identity of the phone", name, answer)
		}
	}
	if answer := p.ask(t, numenv1connect.IdentityServiceCancelLinkProcedure, map[string]any{}); answer["error"] != nil {
		t.Errorf("CancelLink answered %v", answer)
	}
}

func TestAPhoneWithoutAnIdentityRefusesATextThatIsNotALink(t *testing.T) {
	keys := newMemoryKeyVault()
	p := startPhone(t, t.TempDir(), keys)

	answer := p.ask(t, numenv1connect.IdentityServiceStartLinkProcedure, map[string]any{"role": "LINK_ROLE_JOINER", "mode": "LINK_MODE_SCAN", "scannedText": "Shopping list"})

	if answer["error"] != "ERROR_CODE_LINK_TEXT_INVALID" {
		t.Errorf("StartLink with a text that is not a link answered %v, want ERROR_CODE_LINK_TEXT_INVALID", answer)
	}
	if keys.Has("identity") {
		t.Errorf("a refused link left an identity: the key store holds %v", keys.getNames())
	}
}

func (p *phone) createIdentity(t *testing.T) map[string]any {
	t.Helper()
	created := p.ask(t, numenv1connect.IdentityServiceCreateIdentityProcedure, map[string]any{"words": p.generateWords(t)})
	found, hasIdentity := created["identity"]
	if !hasIdentity {
		t.Fatalf("CreateIdentity answered %v, want an identity", created)
	}
	return asMap(t, found)
}

func TestThePhoneListsItselfAmongTheDevicesOfItsIdentity(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	own := asString(t, p.createIdentity(t)["deviceFingerprint"])

	devices := asList(t, p.ask(t, numenv1connect.IdentityServiceListDevicesProcedure, map[string]any{})["devices"])

	if len(devices) != 1 {
		t.Fatalf("ListDevices answered %v, want the phone alone", devices)
	}
	if device := asMap(t, devices[0]); device["fingerprint"] != own || device["isThis"] != true {
		t.Errorf("ListDevices answered %v, want the phone %s marked as this device", device, own)
	}
}

func TestThePhoneDoesNotRevokeTheLastDeviceOfItsIdentity(t *testing.T) {
	p := startPhone(t, t.TempDir(), newMemoryKeyVault())
	own := asString(t, p.createIdentity(t)["deviceFingerprint"])

	answer := p.ask(t, numenv1connect.IdentityServiceRevokeDeviceProcedure, map[string]any{"fingerprint": own})

	if answer["error"] != "ERROR_CODE_LAST_DEVICE" {
		t.Errorf("RevokeDevice of the only device answered %v, want ERROR_CODE_LAST_DEVICE", answer)
	}
}

func TestDeleteIdentityRemovesTheIdentityFromThePhone(t *testing.T) {
	keys := newMemoryKeyVault()
	p := startPhone(t, t.TempDir(), keys)
	p.createIdentity(t)

	p.ask(t, numenv1connect.IdentityServiceDeleteIdentityProcedure, map[string]any{})

	if got := p.getAccountFingerprint(t); got != "" {
		t.Errorf("after DeleteIdentity the phone has the identity %q", got)
	}
	if keys.Has("identity") {
		t.Errorf("after DeleteIdentity the key store of the platform holds %v", keys.getNames())
	}
	if _, err := os.Stat(filepath.Join(p.dir, "identity", "chain.bin")); !os.IsNotExist(err) {
		t.Errorf("after DeleteIdentity the chain of the identity is still kept: %v", err)
	}
}
