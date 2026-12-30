package core_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/core"
)

func phoneCall(t *testing.T, running *core.Core, service, method string, body any) (int, map[string]any) {
	t.Helper()
	text, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/numen.v1.%s/%s", running.Port(), service, method)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, bytes.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+running.Token())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("asking %s: %v", method, err)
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
	var fields map[string]any
	if res.StatusCode == http.StatusOK {
		if err := json.Unmarshal(answer, &fields); err != nil {
			t.Fatalf("%s answered %q: %v", method, answer, err)
		}
	}
	return res.StatusCode, fields
}

func askPhone(t *testing.T, running *core.Core, service, method string, body any) map[string]any {
	t.Helper()
	status, fields := phoneCall(t, running, service, method, body)
	if status != http.StatusOK {
		t.Fatalf("%s answered %d", method, status)
	}
	return fields
}

func startVaultsCore(t *testing.T, dir string) *core.Core {
	t.Helper()
	running := core.NewCore()
	if _, err := running.Start(dir); err != nil {
		t.Fatalf("starting: %v", err)
	}
	return running
}

func stopVaultsCore(t *testing.T, running *core.Core) {
	t.Helper()
	// A connection the client dialed and never sent a request on holds Shutdown for five seconds.
	http.DefaultClient.CloseIdleConnections()
	if err := running.Stop(); err != nil {
		t.Error(err)
	}
}

func getOpenVaultName(t *testing.T, running *core.Core) string {
	t.Helper()
	return asString(t, askPhone(t, running, "VaultService", "GetVaultState", map[string]any{})["name"])
}

func createPhoneVault(t *testing.T, running *core.Core, dir, name string) string {
	t.Helper()
	suggested := askPhone(t, running, "RemoteVaultService", "SuggestVaultPath",
		map[string]any{"name": name, "folder": filepath.Join(dir, "vaults")})
	added := askPhone(t, running, "VaultsService", "AddVault",
		map[string]any{"path": asString(t, suggested["path"]), "name": name})
	return asString(t, asMap(t, added["vault"])["id"])
}

func TestTheNewVaultOpensAndStaysOpenAfterARestart(t *testing.T) {
	dir := t.TempDir()
	running := startVaultsCore(t, dir)
	first := getOpenVaultName(t, running)

	id := createPhoneVault(t, running, dir, "Garden")
	if answer := askPhone(t, running, "VaultsService", "OpenVault", map[string]any{"id": id}); answer["error"] != nil {
		t.Fatalf("opening the vault answered %v", answer)
	}
	if got := getOpenVaultName(t, running); got != "Garden" {
		t.Fatalf("the open vault is %q, want Garden", got)
	}
	made := asString(t, askPhone(t, running, "NoteService", "CreateNote", map[string]any{"title": "Shopping list", "folder": ""})["path"])
	if _, err := os.Stat(filepath.Join(dir, "vaults", "Garden", made)); err != nil {
		t.Fatalf("the note is not in the folder of the vault: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "vault", made)); err == nil {
		t.Fatal("the note was written to the first vault")
	}
	listed := asList(t, askPhone(t, running, "VaultsService", "ListVaults", map[string]any{})["vaults"])
	if len(listed) != 2 {
		t.Fatalf("the phone lists %d vaults, want 2", len(listed))
	}
	stopVaultsCore(t, running)

	again := startVaultsCore(t, dir)
	t.Cleanup(func() { stopVaultsCore(t, again) })
	if got := getOpenVaultName(t, again); got != "Garden" {
		t.Fatalf("after a restart the open vault is %q, want Garden", got)
	}
	var firstID string
	for _, one := range asList(t, askPhone(t, again, "VaultsService", "ListVaults", map[string]any{})["vaults"]) {
		if vault := asMap(t, one); vault["name"] == first {
			firstID = asString(t, vault["id"])
		}
	}
	askPhone(t, again, "VaultsService", "OpenVault", map[string]any{"id": firstID})
	if got := getOpenVaultName(t, again); got != first {
		t.Fatalf("the open vault is %q, want %q", got, first)
	}
	if _, err := os.Stat(filepath.Join(dir, "vaults", "Garden", made)); err != nil {
		t.Fatalf("switching took the note away: %v", err)
	}
}

func TestTheVaultsOfThePhoneOpenAfterItsFolderMoved(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "container-1")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const closedServer = "http://127.0.0.1:9"
	writeSettingsFile(t, dir, fmt.Sprintf(
		`{"v":1,%[2]q:{"server":%[1]q},%[3]q:{"server":%[1]q,"signInServer":%[1]q},%[4]q:{"server":%[1]q,"signInServer":%[1]q}}`,
		closedServer, accountPlugin, syncPlugin, computePlugin))
	running := startVaultsCore(t, dir)
	first := getOpenVaultName(t, running)
	createNote := func(title string) string {
		t.Helper()
		return asString(t, askPhone(t, running, "NoteService", "CreateNote", map[string]any{"title": title})["path"])
	}
	firstNote := createNote("Shopping list")
	garden := createPhoneVault(t, running, dir, "Garden")
	askPhone(t, running, "VaultsService", "OpenVault", map[string]any{"id": garden})
	gardenNote := createNote("Marigolds")
	stopVaultsCore(t, running)
	moved := filepath.Join(parent, "container-2")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}

	again := startVaultsCore(t, moved)
	t.Cleanup(func() { stopVaultsCore(t, again) })

	expectOpenVault := func(name, note string) {
		t.Helper()
		if got := getOpenVaultName(t, again); got != name {
			t.Errorf("the open vault is %q, want %q", got, name)
		}
		status, read := phoneCall(t, again, "NoteService", "ReadNote", map[string]any{"path": note})
		if status != http.StatusOK || read["error"] != nil {
			t.Errorf("reading %s of the vault %s answered %d %v", note, name, status, read)
		}
	}
	expectOpenVault("Garden", gardenNote)
	var firstID string
	for _, one := range asList(t, askPhone(t, again, "VaultsService", "ListVaults", map[string]any{})["vaults"]) {
		vault := asMap(t, one)
		if vault["isMissing"] == true {
			t.Errorf("the vault %v is missing at %v", vault["name"], vault["path"])
		}
		if vault["name"] == first {
			firstID = asString(t, vault["id"])
		}
	}
	askPhone(t, again, "VaultsService", "OpenVault", map[string]any{"id": firstID})
	expectOpenVault(first, firstNote)
}

func TestTheVaultsOfThePhoneStayInItsFolder(t *testing.T) {
	dir := t.TempDir()
	running := startVaultsCore(t, dir)
	t.Cleanup(func() { stopVaultsCore(t, running) })
	outside := t.TempDir()

	for _, call := range []struct{ service, method string }{
		{"VaultsService", "AddVault"},
		{"RemoteVaultService", "OpenRemoteVault"},
	} {
		status, _ := phoneCall(t, running, call.service, call.method, map[string]any{"path": outside, "remoteId": "r-1"})
		if status != http.StatusForbidden {
			t.Errorf("%s of a folder outside the phone answered %d", call.method, status)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "vault")); err != nil {
		t.Fatalf("the first vault is gone: %v", err)
	}
}

func TestAVaultCallWithoutTheTokenMakesNoFolder(t *testing.T) {
	dir := t.TempDir()
	running := startVaultsCore(t, dir)
	t.Cleanup(func() { stopVaultsCore(t, running) })
	folder := filepath.Join(dir, "vaults", "Garden")
	text, err := json.Marshal(map[string]any{"path": folder, "name": "Garden"})
	if err != nil {
		t.Fatal(err)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d/numen.v1.VaultsService/AddVault", running.Port())
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, bytes.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("AddVault without the token answered %d", res.StatusCode)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Errorf("AddVault without the token made the folder: %v", err)
	}
}

func TestAVaultThatSyncsNothingIsNotRemovedAsACopy(t *testing.T) {
	dir := t.TempDir()
	running := startVaultsCore(t, dir)
	t.Cleanup(func() { stopVaultsCore(t, running) })
	id := createPhoneVault(t, running, dir, "Garden")

	status, answer := phoneCall(t, running, "RemoteVaultService", "RemoveVaultCopy", map[string]any{"vaultId": id})

	if status == http.StatusOK && answer["error"] == nil {
		t.Fatalf("removing the copy of a vault that syncs nothing answered %v", answer)
	}
	if _, err := os.Stat(filepath.Join(dir, "vaults", "Garden")); err != nil {
		t.Fatalf("the folder of the vault is gone: %v", err)
	}
	listed := asList(t, askPhone(t, running, "VaultsService", "ListVaults", map[string]any{})["vaults"])
	if len(listed) != 2 {
		t.Errorf("the phone lists %d vaults, want 2", len(listed))
	}
}

func TestAVaultIsRenamedOnThePhone(t *testing.T) {
	dir := t.TempDir()
	running := startVaultsCore(t, dir)
	t.Cleanup(func() { stopVaultsCore(t, running) })
	id := createPhoneVault(t, running, dir, "Garden")
	askPhone(t, running, "VaultsService", "OpenVault", map[string]any{"id": id})

	if answer := askPhone(t, running, "VaultsService", "RenameVault", map[string]any{"id": id, "name": "Allotment"}); answer["error"] != nil {
		t.Fatalf("renaming the vault answered %v", answer)
	}

	if got := getOpenVaultName(t, running); got != "Allotment" {
		t.Errorf("the open vault is %q, want Allotment", got)
	}
}

func TestTheFirstVaultStaysDeletedAfterARestart(t *testing.T) {
	dir := t.TempDir()
	running := startVaultsCore(t, dir)
	first := asString(t, askPhone(t, running, "VaultService", "GetVaultState", map[string]any{})["id"])
	id := createPhoneVault(t, running, dir, "Garden")
	askPhone(t, running, "VaultsService", "OpenVault", map[string]any{"id": id})

	if answer := askPhone(t, running, "VaultsService", "RemoveVault", map[string]any{"id": first, "isFolderTrashed": true}); answer["error"] != nil {
		t.Fatalf("deleting the vault answered %v", answer)
	}

	if _, err := os.Stat(filepath.Join(dir, "vault")); !os.IsNotExist(err) {
		t.Errorf("the folder of the vault is still there: %v", err)
	}
	stopVaultsCore(t, running)
	again := startVaultsCore(t, dir)
	t.Cleanup(func() { stopVaultsCore(t, again) })
	listed := asList(t, askPhone(t, again, "VaultsService", "ListVaults", map[string]any{})["vaults"])
	if len(listed) != 1 || getOpenVaultName(t, again) != "Garden" {
		t.Errorf("after a restart the phone lists %v, want Garden alone", listed)
	}
	if _, err := os.Stat(filepath.Join(dir, "vault")); !os.IsNotExist(err) {
		t.Errorf("the restart made the folder of the deleted vault again: %v", err)
	}
}
