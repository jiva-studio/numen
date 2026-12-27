//go:build unix

package core

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func makeVaultsFolder(t *testing.T) string {
	t.Helper()
	vaultsDir := filepath.Join(t.TempDir(), vaultsFolder)
	if err := os.Mkdir(vaultsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return vaultsDir
}

func newAddVaultRequest(vaultsDir, name string) string {
	return fmt.Sprintf(`{"path":%q,"name":%q}`, filepath.Join(vaultsDir, name), name)
}

func serveVaultCall(t *testing.T, vaultsDir string, core *coreBehindFilter, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	answer := httptest.NewRecorder()
	limitVaultCalls(vaultsDir, filterToken, core).ServeHTTP(answer, request)
	return answer
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func TestTheFolderOfANewVaultIsMadeOpenToReadForEveryone(t *testing.T) {
	setUmask(t, 0)
	vaultsDir := makeVaultsFolder(t)
	core := &coreBehindFilter{t: t}
	body := newAddVaultRequest(vaultsDir, "Garden")

	answer := serveVaultCall(t, vaultsDir, core, newFilterRequest(t, numenv1connect.VaultsServiceAddVaultProcedure, "application/json", strings.NewReader(body), true))

	if answer.Code != http.StatusOK || core.calls != 1 {
		t.Fatalf("adding the vault answered %d after %d calls of the core", answer.Code, core.calls)
	}
	if string(core.body) != body || core.request.ContentLength != int64(len(body)) {
		t.Errorf("the core got %q of length %d, want %q", core.body, core.request.ContentLength, body)
	}
	info, err := os.Stat(filepath.Join(vaultsDir, "Garden"))
	if err != nil {
		t.Fatalf("the folder of the vault was not made: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o755 {
		t.Errorf("the folder of the vault has the mode %o, want 755", mode)
	}
}

func TestAVaultIsAddedInAFolderThatIsAlreadyThere(t *testing.T) {
	vaultsDir := makeVaultsFolder(t)
	if err := os.Mkdir(filepath.Join(vaultsDir, "Garden"), 0o755); err != nil {
		t.Fatal(err)
	}
	core := &coreBehindFilter{t: t}

	answer := serveVaultCall(t, vaultsDir, core, newFilterRequest(t, numenv1connect.VaultsServiceAddVaultProcedure, "application/json", strings.NewReader(newAddVaultRequest(vaultsDir, "Garden")), true))

	if answer.Code != http.StatusOK || core.calls != 1 {
		t.Errorf("adding the vault of a folder that is there answered %d %q after %d calls of the core", answer.Code, answer.Body, core.calls)
	}
}

func TestAVaultIsNotAddedWhenItsFolderCannotBeMade(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root makes a folder in a folder that is read only")
	}
	missing := filepath.Join(t.TempDir(), vaultsFolder)
	readOnly := makeVaultsFolder(t)
	if err := os.Chmod(readOnly, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(readOnly, 0o755); err != nil {
			t.Error(err)
		}
	})
	for _, vaultsDir := range []string{missing, readOnly} {
		core := &coreBehindFilter{t: t}

		answer := serveVaultCall(t, vaultsDir, core, newFilterRequest(t, numenv1connect.VaultsServiceAddVaultProcedure, "application/json", strings.NewReader(newAddVaultRequest(vaultsDir, "Garden")), true))

		if answer.Code != http.StatusInternalServerError || core.calls != 0 {
			t.Errorf("adding a vault in %s answered %d after %d calls of the core, want %d and none", vaultsDir, answer.Code, core.calls, http.StatusInternalServerError)
		}
	}
}

func TestThePhoneAddsAVaultWithARequestOfTheLargestSizeAndRefusesALargerOne(t *testing.T) {
	const largest = 64 * 1024
	for _, size := range []int{largest, largest + 1} {
		vaultsDir := makeVaultsFolder(t)
		core := &coreBehindFilter{t: t}
		body := padJSON(t, newAddVaultRequest(vaultsDir, "Garden"), size)

		answer := serveVaultCall(t, vaultsDir, core, newFilterRequest(t, numenv1connect.VaultsServiceAddVaultProcedure, "application/json", strings.NewReader(string(body)), true))

		isAdded := answer.Code == http.StatusOK && core.calls == 1 && isFolder(filepath.Join(vaultsDir, "Garden"))
		if isAdded != (size == largest) {
			t.Errorf("a request of %d bytes answered %d after %d calls of the core", size, answer.Code, core.calls)
		}
		if size > largest && (answer.Code != http.StatusRequestEntityTooLarge || strings.Count(answer.Body.String(), "\n") != 1) {
			t.Errorf("a request of %d bytes answered %d %q, want %d and one refusal", size, answer.Code, answer.Body, http.StatusRequestEntityTooLarge)
		}
	}
}

func TestAVaultRequestThePhoneCannotReadMakesNoFolder(t *testing.T) {
	for _, test := range []struct {
		name string
		read func(t *testing.T, vaultsDir string) *http.Request
	}{
		{"a request whose connection drops", func(t *testing.T, vaultsDir string) *http.Request {
			t.Helper()
			return newFilterRequest(t, numenv1connect.VaultsServiceAddVaultProcedure, "application/json", failAfter(newAddVaultRequest(vaultsDir, "Garden")), true)
		}},
		{"a request without a media type", func(t *testing.T, vaultsDir string) *http.Request {
			t.Helper()
			return newFilterRequest(t, numenv1connect.VaultsServiceAddVaultProcedure, ";", strings.NewReader(newAddVaultRequest(vaultsDir, "Garden")), true)
		}},
		{"a binary request cut after its folder", func(t *testing.T, vaultsDir string) *http.Request {
			t.Helper()
			body := cutAfterMessage(t, &v1.AddVaultRequest{Path: filepath.Join(vaultsDir, "Garden"), Name: "Garden"})
			return newFilterRequest(t, numenv1connect.VaultsServiceAddVaultProcedure, "application/proto", strings.NewReader(string(body)), true)
		}},
	} {
		vaultsDir := makeVaultsFolder(t)
		core := &coreBehindFilter{t: t}

		answer := serveVaultCall(t, vaultsDir, core, test.read(t, vaultsDir))

		if answer.Code != http.StatusBadRequest || strings.Count(answer.Body.String(), "\n") != 1 || core.calls != 0 || isFolder(filepath.Join(vaultsDir, "Garden")) {
			t.Errorf("%s answered %d %q after %d calls of the core, want %d with one refusal, none and no folder", test.name, answer.Code, answer.Body, core.calls, http.StatusBadRequest)
		}
	}
}

func TestAVaultOfARelativeFolderIsRefused(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir(vaultsFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	core := &coreBehindFilter{t: t}
	body := `{"path":"vaults/Garden","name":"Garden"}`

	answer := serveVaultCall(t, vaultsFolder, core, newFilterRequest(t, numenv1connect.VaultsServiceAddVaultProcedure, "application/json", strings.NewReader(body), true))

	if answer.Code != http.StatusForbidden || core.calls != 0 || isFolder(filepath.Join(vaultsFolder, "Garden")) {
		t.Errorf("adding the relative folder vaults/Garden answered %d after %d calls of the core", answer.Code, core.calls)
	}
}

func TestOnlyTheTokenOfThePhoneIsABearerToken(t *testing.T) {
	for _, test := range []struct {
		authorization string
		isAccepted    bool
	}{
		{"Bearer " + filterToken, true},
		{"\u00a0Bearer " + filterToken + "\u00a0", true},
		{filterToken, false},
		{"Bearer another-token", false},
		{"", false},
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
		request.Header.Set("Authorization", test.authorization)
		if got := hasBearerToken(request, filterToken); got != test.isAccepted {
			t.Errorf("the authorization %q is accepted: %t, want %t", test.authorization, got, test.isAccepted)
		}
	}
}

func TestTheVaultsFolderItselfIsNoVault(t *testing.T) {
	core := &coreBehindFilter{t: t}

	answer := serveVaultCall(t, "/", core, newFilterRequest(t, numenv1connect.VaultsServiceAddVaultProcedure, "application/json", strings.NewReader(`{"path":"/","name":"Garden"}`), true))

	if answer.Code != http.StatusForbidden || core.calls != 0 {
		t.Errorf("adding the vaults folder / as a vault answered %d after %d calls of the core, want %d and none", answer.Code, core.calls, http.StatusForbidden)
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
