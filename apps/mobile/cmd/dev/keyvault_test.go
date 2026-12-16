//go:build numen_debug && unix

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/bind"
)

func TestFileKeyVaultSetsGetsAndDeletesKeys(t *testing.T) {
	var vault bind.KeyVault = fileKeyVault(filepath.Join(t.TempDir(), "dev-keys.json"))

	if err := vault.Set("identity", "record"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if got, err := vault.Get("identity"); err != nil || got != "record" {
		t.Errorf("Get answered %q, %v, want %q", got, err, "record")
	}
	if !vault.Has("identity") {
		t.Error("Has is false for a key that was set")
	}
	if err := vault.Delete("identity"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if vault.Has("identity") {
		t.Error("Has is true for a deleted key")
	}
	if got, err := vault.Get("identity"); err != nil || got != "" {
		t.Errorf("Get of a deleted key answered %q, %v, want the empty string", got, err)
	}
}

func TestFileKeyVaultWithoutFileIsEmpty(t *testing.T) {
	var vault bind.KeyVault = fileKeyVault(filepath.Join(t.TempDir(), "dev-keys.json"))

	if vault.Has("identity") {
		t.Error("Has is true in a vault with no file")
	}
	if got, err := vault.Get("identity"); err != nil || got != "" {
		t.Errorf("Get in a vault with no file answered %q, %v, want the empty string", got, err)
	}
}

func TestFileKeyVaultKeepsKeysForTheNextVaultOverTheSameFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dev-keys.json")
	var first bind.KeyVault = fileKeyVault(path)
	if err := first.Set("identity", "record"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := first.Set("pending-restore", "words"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	var again bind.KeyVault = fileKeyVault(path)

	for name, want := range map[string]string{"identity": "record", "pending-restore": "words"} {
		if got, err := again.Get(name); err != nil || got != want {
			t.Errorf("Get(%q) answered %q, %v, want %q", name, got, err, want)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the key file has mode %o, want 600", mode)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the folder of the key file holds %v, want only the key file", entries)
	}
}
