package vaultwriter

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func TestGetRelativeNameAndPathPredicates(t *testing.T) {
	root := t.TempDir()
	if got, err := getRelativeName(root, filepath.Join(root, "sub", "a.md")); err != nil || got != filepath.Join("sub", "a.md") {
		t.Fatalf("inside = (%q, %v)", got, err)
	}
	if _, err := getRelativeName(root, filepath.Dir(root)); !errors.Is(err, vault.ErrOutside) {
		t.Fatalf("parent = %v, want ErrOutside", err)
	}
	if _, err := getRelativeName(root, filepath.Join(filepath.Dir(root), "other.md")); !errors.Is(err, vault.ErrOutside) {
		t.Fatalf("sibling = %v, want ErrOutside", err)
	}

	w, err := OpenForWriting(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !w.isOurs(".trash/old.md") || !w.isOurs(".TRASH/sub/old.md") || !w.isOurs(".numen/state.json") {
		t.Fatalf("expected trash and service dirs to be ours")
	}
	if w.isOurs("notes/a.md") {
		t.Fatalf("regular note should not be ours")
	}
	if !w.isReachable(".trash/old.md") || !w.isReachable("notes/a.md") {
		t.Fatalf("expected trash and regular note to be reachable")
	}
	if w.isWritableFile(".numen/config.json") {
		t.Fatalf("service folder file must not be writable")
	}
	if !w.isWritableNote("notes/a.md") || w.isWritableNote("notes/a.txt") || w.isWritableNote(".numen/a.md") {
		t.Fatalf("isWritableNote predicates mismatch")
	}
}

func TestVaultWriterStaleMoveImportAndVersionHelpers(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Errorf("close root: %v", closeErr)
		}
	}()

	goodHash := domain.HashContent([]byte("hello"))

	// isStale: zero baseline, matching hash, mismatched hash, canceled context.
	if stale, err := isStale(ctx, root, "a.md", domain.FileStat{}); err != nil || stale {
		t.Fatalf("zero baseline = (%v, %v)", stale, err)
	}
	if stale, err := isStale(ctx, root, "a.md", domain.FileStat{Hash: goodHash}); err != nil || stale {
		t.Fatalf("matching hash = (%v, %v)", stale, err)
	}
	if stale, err := isStale(ctx, root, "a.md", domain.FileStat{Hash: "wrong"}); err != nil || !stale {
		t.Fatalf("mismatched hash = (%v, %v)", stale, err)
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := isStale(cancelCtx, root, "a.md", domain.FileStat{Hash: goodHash}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled isStale = %v", err)
	}

	// checkReplaceBaseline: zero ok, missing file -> ErrStale, stale hash -> ErrStale, matching ok.
	if err := checkReplaceBaseline(ctx, root, "missing.md", "missing.md", domain.FileStat{}); err != nil {
		t.Fatalf("zero baseline replace = %v", err)
	}
	if err := checkReplaceBaseline(ctx, root, "missing.md", "missing.md", domain.FileStat{Hash: goodHash}); !errors.Is(err, edit.ErrStale) {
		t.Fatalf("missing file replace = %v", err)
	}
	if err := checkReplaceBaseline(ctx, root, "a.md", "a.md", domain.FileStat{Hash: "wrong"}); !errors.Is(err, edit.ErrStale) {
		t.Fatalf("stale replace = %v", err)
	}
	if err := checkReplaceBaseline(ctx, root, "a.md", "a.md", domain.FileStat{Hash: goodHash}); err != nil {
		t.Fatalf("fresh replace = %v", err)
	}

	// getWriteMode: directory fails, missing with stat -> ErrStale, missing without stat -> newFileMode, stale -> ErrStale.
	if _, err := getWriteMode(ctx, root, "folder", "folder", domain.FileStat{}); err == nil || !strings.Contains(err.Error(), "directory") {
		t.Fatalf("dir getWriteMode = %v", err)
	}
	if _, err := getWriteMode(ctx, root, "missing.md", "missing.md", domain.FileStat{Hash: goodHash}); !errors.Is(err, edit.ErrStale) {
		t.Fatalf("missing with stat = %v", err)
	}
	if mode, err := getWriteMode(ctx, root, "missing.md", "missing.md", domain.FileStat{}); err != nil || mode != newFileMode {
		t.Fatalf("missing without stat = (%v, %v)", mode, err)
	}
	if _, err := getWriteMode(ctx, root, "a.md", "a.md", domain.FileStat{Hash: "wrong"}); !errors.Is(err, edit.ErrStale) {
		t.Fatalf("stale getWriteMode = %v", err)
	}

	// checkMoveHash: empty hash or directory -> ErrStale, matching hash -> nil.
	if err := checkMoveHash(ctx, root, "a.md", "a.md", ""); !errors.Is(err, edit.ErrStale) {
		t.Fatalf("empty move hash = %v", err)
	}
	if err := checkMoveHash(ctx, root, "folder", "folder", goodHash); !errors.Is(err, edit.ErrStale) {
		t.Fatalf("dir move hash = %v", err)
	}
	if err := checkMoveHash(ctx, root, "a.md", "a.md", goodHash); err != nil {
		t.Fatalf("valid move hash = %v", err)
	}

	// checkMoveTarget: missing target ok when !isAliasRequired, errors when isAliasRequired, same file ok, different file ErrAlreadyExists.
	if err := checkMoveTarget(root, "a.md", "new.md", "a.md", "new.md", false); err != nil {
		t.Fatalf("missing target !alias = %v", err)
	}
	if err := checkMoveTarget(root, "a.md", "new.md", "a.md", "new.md", true); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing target alias = %v", err)
	}
	if err := checkMoveTarget(root, "a.md", "a.md", "a.md", "a.md", true); err != nil {
		t.Fatalf("same file move target = %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.md"), []byte("b"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := checkMoveTarget(root, "a.md", "b.md", "a.md", "b.md", false); !errors.Is(err, vault.ErrAlreadyExists) {
		t.Fatalf("different file move target = %v", err)
	}

	// checkImportTarget: existing fails with ErrAlreadyExists, missing succeeds.
	if err := checkImportTarget(root, "a.md", "a.md"); !errors.Is(err, vault.ErrAlreadyExists) {
		t.Fatalf("existing import target = %v", err)
	}
	if err := checkImportTarget(root, "new.md", "new.md"); err != nil {
		t.Fatalf("missing import target = %v", err)
	}

	// VaultWriters.GetVersion returns 0 when Locks is nil.
	writers := VaultWriters{}
	if got := writers.GetVersion(domain.Vault{Path: dir}); got != 0 {
		t.Fatalf("nil locks version = %d", got)
	}
}
