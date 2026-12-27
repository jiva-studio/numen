package vaultconfig

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

func TestInitializeWritesTheIdentityFileAloneAndKeepsItOnASecondCall(t *testing.T) {
	root := t.TempDir()
	first, err := Initialize(root, DefaultServiceDir, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !ulid.IsValid(first.ID) || first.Version != 1 {
		t.Errorf("the identity is %q in version %d, want a ULID in version 1", first.ID, first.Version)
	}
	entries, err := os.ReadDir(filepath.Join(root, DefaultServiceDir))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != configName {
		t.Fatalf("service folder holds %v, want only %s", entries, configName)
	}
	second, err := Initialize(root, DefaultServiceDir, time.Unix(2, 0))
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Fatalf("identity %s became %s", first.ID, second.ID)
	}
}

func TestInitializeWritesOnlyIntoTheServiceFolder(t *testing.T) {
	dir := t.TempDir()
	if _, err := Initialize(dir, "", time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != DefaultServiceDir {
		t.Errorf("initialize touched %v, want only %s", entries, DefaultServiceDir)
	}
}

func TestServiceFolderNameIsASetting(t *testing.T) {
	dir := t.TempDir()
	if _, err := Initialize(dir, "_numen", time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "_numen", "config.json")); err != nil {
		t.Errorf("configured service folder not used: %v", err)
	}
}

func TestReadConfigDistinguishesMissingFromCorrupt(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadConfig(dir, ""); !errors.Is(err, ErrNotAVault) {
		t.Errorf("missing configuration gave %v, want ErrNotAVault", err)
	}

	svc := filepath.Join(dir, DefaultServiceDir)
	if err := os.MkdirAll(svc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(svc, "config.json"), []byte(`{"v":1,"id":"nonsense"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// A corrupt identity is not "no vault here": treating it as absent would
	// mint a second identity for a vault that already has one.
	err := func() error { _, e := ReadConfig(dir, ""); return e }()
	if err == nil || errors.Is(err, ErrNotAVault) {
		t.Errorf("corrupt identity gave %v", err)
	}
	if !errors.Is(err, ulid.ErrInvalid) {
		t.Errorf("error does not say what is wrong: %v", err)
	}
}
