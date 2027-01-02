package derivedfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestTheIdentityCacheChecksTheFileSizeAndTime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	original, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	info := &fileInfo{stat: original}
	if !info.isSameFile(original) || (*fileInfo)(nil).isSameFile(original) {
		t.Fatal("the cache should match only the saved identity")
	}
	if err := os.WriteFile(path, []byte("ab"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, original.ModTime(), original.ModTime()); err != nil {
		t.Fatal(err)
	}
	resized, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.isSameFile(resized) {
		t.Error("a changed size matched the cached file")
	}
	later := original.ModTime().Add(time.Hour)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	updated, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if (&fileInfo{stat: resized}).isSameFile(updated) {
		t.Error("a changed modification time matched the cached file")
	}
}

func TestAStoreCachesTheIdentityAndRefreshesItsLocations(t *testing.T) {
	root := t.TempDir()
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}
	d, err := OpenDerived(root, vaultconfig.Options{}, "area")
	if err != nil {
		t.Fatal(err)
	}
	cached := d.last.Load()
	if cached == nil || d.where.Load() == nil {
		t.Fatal("opening the store did not cache its identity and folders")
	}
	if err := d.checkVaultIdentity(); err != nil || d.last.Load() != cached {
		t.Fatalf("unchanged identity = %v, want the cached file", err)
	}
	d.last.Store(nil)
	d.where.Store(nil)
	if err := d.checkVaultIdentity(); err != nil || d.where.Load() == nil || d.last.Load() == nil {
		t.Fatalf("refreshing the cache = %v, want identity and locations", err)
	}
	d.where.Store(nil)
	resolved, err := vaultconfig.GetDeepestExisting(filepath.Join(d.root, "area"))
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := d.isEnclosedBy(resolved, "area"); err != nil || !ok || d.where.Load() == nil {
		t.Errorf("location lookup = %t, %v, want the refreshed cache", ok, err)
	}
}

func TestAStoreRejectsAnUnreadableIdentity(t *testing.T) {
	root := t.TempDir()
	d, err := OpenDerived(root, vaultconfig.Options{}, "area")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(d.root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vaultconfig.GetConfigPath(root, d.service), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenDerived(root, vaultconfig.Options{}, "area"); err == nil {
		t.Error("opened a store with a malformed identity")
	}
	if err := d.checkVaultIdentity(); err == nil {
		t.Error("the existing store accepted a malformed identity")
	}
}

func TestStoreErrorsPreserveTheCauseAndZeroSizes(t *testing.T) {
	root := t.TempDir()
	d, err := OpenDerived(root, vaultconfig.Options{}, "area")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	const name = "area/file"
	if file, size, err := d.Open(ctx, name); !errors.Is(err, fs.ErrNotExist) || file != nil || size != 0 {
		t.Errorf("open missing file = %v, %d, %v", file, size, err)
	}
	if _, err := statName(d, name); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat missing file = %v", err)
	}
	if err := d.Rename(ctx, name, "area/new"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("rename in missing store = %v", err)
	}
	if err := d.Write(ctx, name, []byte("content")); err != nil {
		t.Fatal(err)
	}
	if file, size, err := d.Open(ctx, "area/missing"); !errors.Is(err, fs.ErrNotExist) || file != nil || size != 0 {
		t.Errorf("open missing file under the store = %v, %d, %v", file, size, err)
	}
	if _, err := d.Read(ctx, "area/missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("read missing file = %v", err)
	}
	if err := d.Remove(ctx, "area/missing"); err != nil {
		t.Errorf("removing missing file = %v", err)
	}
	if err := d.Remove(ctx, "area"); err == nil {
		t.Error("removing a nonempty directory as a file succeeded")
	}
	if err := d.Rename(ctx, name, "area/missing/file"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("rename to missing directory = %v", err)
	}
	if _, err := d.ClaimName(ctx, name+"/child"); err == nil {
		t.Error("claim under a file succeeded")
	}
	if err := d.Write(ctx, name+"/child", nil); err == nil {
		t.Error("write under a file succeeded")
	}
	if err := d.Append(ctx, name+"/child", nil); err == nil {
		t.Error("append under a file succeeded")
	}
	if _, err := d.WriteStream(ctx, name+"/child", strings.NewReader("child")); err == nil {
		t.Error("stream under a file succeeded")
	}
	if _, err := d.WriteStream(ctx, "area", strings.NewReader("child")); err == nil {
		t.Error("replacing a directory with a stream succeeded")
	}
	if err := d.Append(ctx, "area", []byte("child")); err == nil {
		t.Error("appending to a directory succeeded")
	}
}

func TestStoreRejectsNamesOutsideItsAreas(t *testing.T) {
	d, err := OpenDerived(t.TempDir(), vaultconfig.Options{}, "area")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	const outside = "../outside"
	if _, err := d.Read(ctx, "other/file"); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("unknown area = %v", err)
	}
	if _, err := d.Read(ctx, outside); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("read = %v", err)
	}
	if _, err := statName(d, outside); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("stat = %v", err)
	}
	if file, size, err := d.Open(ctx, outside); !errors.Is(err, vault.ErrOutside) || file != nil || size != 0 {
		t.Errorf("open = %v, %d, %v", file, size, err)
	}
	if _, err := d.WriteStream(ctx, outside, strings.NewReader("text")); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("write stream = %v", err)
	}
	if err := d.Remove(ctx, outside); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("remove = %v", err)
	}
	if err := d.RemoveAll(ctx, outside); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("remove all = %v", err)
	}
	if err := d.Rename(ctx, outside, "area/file"); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("rename from outside = %v", err)
	}
	if err := d.Rename(ctx, "area/file", outside); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("rename to outside = %v", err)
	}
}

func TestClosingAFilePreservesBothErrors(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "close")
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("read failed")
	got := failure
	closeAndJoin(&got, file)
	if !errors.Is(got, failure) || !errors.Is(got, fs.ErrClosed) {
		t.Errorf("close = %v, want both errors", got)
	}
}
