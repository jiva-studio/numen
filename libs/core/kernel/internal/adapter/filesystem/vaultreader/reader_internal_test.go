package vaultreader

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

type errDirEntry struct {
	name string
	mode fs.FileMode
	err  error
}

func (e errDirEntry) Name() string               { return e.name }
func (e errDirEntry) IsDir() bool                { return e.mode.IsDir() }
func (e errDirEntry) Type() fs.FileMode          { return e.mode.Type() }
func (e errDirEntry) Info() (fs.FileInfo, error) { return nil, e.err }

type errReader struct {
	err error
}

func (e errReader) Read(_ []byte) (int, error) { return 0, e.err }

func TestOpenResolvesSymlinkAndPreservesFallbackIgnore(t *testing.T) {
	realRoot := t.TempDir()
	linkParent := t.TempDir()
	linkRoot := filepath.Join(linkParent, "vault-link")
	if err := os.Symlink(realRoot, linkRoot); err != nil {
		t.Fatal(err)
	}

	serviceDir := filepath.Join(realRoot, vaultconfig.DefaultServiceDir)
	if err := os.MkdirAll(serviceDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Vault config with empty ignore list preserves caller's fallback ignore rules.
	cfgJSON := `{"v":1,"id":"01ARZ3NDEKTSV4RRFFQ69G5FAV"}`
	if err := os.WriteFile(filepath.Join(serviceDir, "config.json"), []byte(cfgJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realRoot, "keep.md"), []byte("# Keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realRoot, "skip.tmp"), []byte("tmp"), 0o644); err != nil {
		t.Fatal(err)
	}

	reader, err := Open(linkRoot, vaultconfig.Options{Ignore: []string{"*.tmp"}})
	if err != nil {
		t.Fatal(err)
	}
	wantRoot, err := filepath.EvalSymlinks(realRoot)
	if err != nil {
		t.Fatal(err)
	}
	if reader.Root() != wantRoot {
		t.Fatalf("Root() = %q, want %q", reader.Root(), wantRoot)
	}

	var walked []string
	if err := reader.WalkFiles(t.Context(), func(st domain.FileStat) error {
		walked = append(walked, st.Path)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(walked) != 1 || walked[0] != "keep.md" {
		t.Fatalf("walked = %v, want [keep.md]", walked)
	}
}

func TestWalkFilesEdgeCases(t *testing.T) {
	t.Run("returns context error when canceled", func(t *testing.T) {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "a.md"), []byte("hi"), 0o644); err != nil {
			t.Fatal(err)
		}
		reader, err := Open(root, vaultconfig.Options{})
		if err != nil {
			t.Fatal(err)
		}
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		if err := reader.WalkFiles(canceled, func(_ domain.FileStat) error { return nil }); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	})

	t.Run("does not skip vault root named like service or hidden folder", func(t *testing.T) {
		hiddenRoot := filepath.Join(t.TempDir(), ".hidden-vault")
		if err := os.MkdirAll(hiddenRoot, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(hiddenRoot, "note.md"), []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
		reader, err := Open(hiddenRoot, vaultconfig.Options{ServiceDir: ".hidden-vault"})
		if err != nil {
			t.Fatal(err)
		}
		var walked []string
		if err := reader.WalkFiles(t.Context(), func(st domain.FileStat) error {
			walked = append(walked, st.Path)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if len(walked) != 1 || walked[0] != "note.md" {
			t.Fatalf("walked = %v, want [note.md]", walked)
		}
	})

	t.Run("propagates directory read error", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("chmod 000 does not deny read on Windows or as root")
		}
		root := t.TempDir()
		locked := filepath.Join(root, "locked")
		if err := os.Mkdir(locked, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(locked, 0o755); err != nil {
				t.Error(err)
			}
		})

		reader, err := Open(root, vaultconfig.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err := reader.WalkFiles(t.Context(), func(_ domain.FileStat) error { return nil }); err == nil {
			t.Fatal("expected error walking unreadable directory")
		}
	})

	t.Run("getWalkedFileStat propagates entry info error", func(t *testing.T) {
		reader, err := Open(t.TempDir(), vaultconfig.Options{})
		if err != nil {
			t.Fatal(err)
		}
		sentinel := errors.New("stat failed")
		entry := errDirEntry{name: "note.md", err: sentinel}
		if _, err := reader.getWalkedFileStat(filepath.Join(reader.root, "note.md"), entry); !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want sentinel", err)
		}
	})
}

func TestGetRelPathAndGetRelativePath(t *testing.T) {
	root := t.TempDir()
	reader, err := Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}

	if got := reader.getRelPath(reader.root); got != "" {
		t.Fatalf("getRelPath(root) = %q, want empty", got)
	}
	if got := reader.getRelPath(reader.root[:len(reader.root)-1]); got != "" {
		t.Fatalf("getRelPath(shorter) = %q, want empty", got)
	}

	sep := string(filepath.Separator)
	slashRoot := &VaultReader{root: sep}
	if got := slashRoot.getRelPath(sep + "a.md"); got != "a.md" {
		t.Fatalf("getRelPath with trailing separator root = %q, want a.md", got)
	}

	rel, inside := reader.getRelativePath(filepath.Join(reader.root, "notes", "a.md"))
	if !inside || rel != "notes/a.md" {
		t.Fatalf("getRelativePath(inside) = (%q, %v), want (notes/a.md, true)", rel, inside)
	}
	if rel, inside := reader.getRelativePath(filepath.Dir(reader.root)); inside || rel != "" {
		t.Fatalf("getRelativePath(parent) = (%q, %v), want (\"\", false)", rel, inside)
	}
	if rel, inside := reader.getRelativePath(filepath.Join(filepath.Dir(reader.root), "other", "a.md")); inside || rel != "" {
		t.Fatalf("getRelativePath(outside) = (%q, %v), want (\"\", false)", rel, inside)
	}
}

func TestListEdgeCases(t *testing.T) {
	root := t.TempDir()
	notesDir := filepath.Join(root, "notes")
	if err := os.Mkdir(notesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notesDir, "a.md"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reader.List(canceled, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("List(canceled) err = %v, want context.Canceled", err)
	}

	if _, err := reader.List(t.Context(), "missing-folder"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("List(missing) err = %v, want fs.ErrNotExist", err)
	}

	_, err = reader.List(t.Context(), "notes//a.md")
	if !errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "list notes/a.md:") {
		t.Fatalf("List(uncleaned file) err = %v, want cleaned path in ErrNotExist", err)
	}

	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		locked := filepath.Join(root, "locked")
		if err := os.Mkdir(locked, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(locked, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Chmod(locked, 0o755); err != nil {
				t.Error(err)
			}
		})
		if _, err := reader.List(t.Context(), "locked"); err == nil {
			t.Fatal("expected error listing unreadable folder")
		}
	}
}

func TestGetEntryInfoAndCompareEntries(t *testing.T) {
	dir := t.TempDir()
	realFile := filepath.Join(dir, "real.md")
	if err := os.WriteFile(realFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	goodLink := filepath.Join(dir, "good.md")
	if err := os.Symlink(realFile, goodLink); err != nil {
		t.Fatal(err)
	}
	brokenLink := filepath.Join(dir, "broken.md")
	if err := os.Symlink(filepath.Join(dir, "missing.md"), brokenLink); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	byName := make(map[string]fs.DirEntry, len(entries))
	for _, e := range entries {
		byName[e.Name()] = e
	}

	info, err := getEntryInfo(realFile, byName["real.md"])
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("getEntryInfo(regular) = (%v, %v)", info, err)
	}
	linkInfo, err := getEntryInfo(goodLink, byName["good.md"])
	if err != nil || !linkInfo.Mode().IsRegular() {
		t.Fatalf("getEntryInfo(good symlink) = (%v, %v)", linkInfo, err)
	}
	if _, err := getEntryInfo(brokenLink, byName["broken.md"]); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("getEntryInfo(broken symlink) err = %v, want fs.ErrNotExist", err)
	}

	folder := domain.Entry{Name: "z", IsFolder: true}
	file := domain.Entry{Name: "a", IsFolder: false}
	if got := compareEntries(folder, file); got != -1 {
		t.Fatalf("compareEntries(folder, file) = %d, want -1", got)
	}
	if got := compareEntries(file, folder); got != 1 {
		t.Fatalf("compareEntries(file, folder) = %d, want 1", got)
	}
	if got := compareEntries(domain.Entry{Name: "A.md"}, domain.Entry{Name: "a.md"}); got >= 0 {
		t.Fatalf("compareEntries(A.md, a.md) = %d, want < 0", got)
	}
	if got := compareEntries(domain.Entry{Name: "a.md"}, domain.Entry{Name: "b.md"}); got >= 0 {
		t.Fatalf("compareEntries(a.md, b.md) = %d, want < 0", got)
	}
}

func TestReadReadAllAndCheckSize(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "exact.md"), bytes.Repeat([]byte("a"), 10), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "over.md"), bytes.Repeat([]byte("a"), 11), 0o644); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(root, vaultconfig.Options{MaxNoteBytes: 10})
	if err != nil {
		t.Fatal(err)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reader.Read(canceled, "exact.md"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Read(canceled) err = %v, want context.Canceled", err)
	}
	if _, err := reader.Read(t.Context(), "missing.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Read(missing) err = %v, want fs.ErrNotExist", err)
	}

	gotExact, err := reader.Read(t.Context(), "exact.md")
	if err != nil || len(gotExact) != 10 {
		t.Fatalf("Read(exact 10 bytes) = (%d, %v), want (10, nil)", len(gotExact), err)
	}
	if _, err := reader.Read(t.Context(), "over.md"); !errors.Is(err, edit.ErrNotANote) {
		t.Fatalf("Read(over 11 bytes) err = %v, want ErrNotANote", err)
	}

	// Small size clamps initial capacity to 512.
	small, err := readAll(strings.NewReader("hello"), 5)
	if err != nil || string(small) != "hello" || cap(small) != 512 {
		t.Fatalf("readAll(small) = (%q, cap=%d, err=%v)", small, cap(small), err)
	}

	// Known large size allocates size+1 capacity.
	payload := bytes.Repeat([]byte("x"), 600)
	large, err := readAll(bytes.NewReader(payload), 600)
	if err != nil || !bytes.Equal(large, payload) || cap(large) != 601 {
		t.Fatalf("readAll(large) len=%d cap=%d err=%v, want len=600 cap=601", len(large), cap(large), err)
	}

	// Zero and negative size hints clamp initial capacity to 512.
	tiny := bytes.Repeat([]byte("y"), 100)
	for _, hint := range []int64{0, -1} {
		gotSmall, err := readAll(bytes.NewReader(tiny), hint)
		if err != nil || !bytes.Equal(gotSmall, tiny) || cap(gotSmall) != 512 {
			t.Fatalf("readAll(hint=%d) len=%d cap=%d err=%v, want len=100 cap=512", hint, len(gotSmall), cap(gotSmall), err)
		}
	}

	// Non-EOF read error is returned.
	sentinel := errors.New("read failed")
	if _, err := readAll(errReader{err: sentinel}, 10); !errors.Is(err, sentinel) {
		t.Fatalf("readAll(errReader) = %v, want sentinel", err)
	}
}

func TestOpenFileAndCheckFileReadable(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "doc.md"), []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reader.Open(canceled, "doc.md"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Open(canceled) err = %v, want context.Canceled", err)
	}
	if _, err := reader.Open(t.Context(), "../escape.md"); err == nil {
		t.Fatal("expected error opening escaping path")
	}
	if _, err := reader.Open(t.Context(), "missing.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Open(missing) err = %v, want fs.ErrNotExist", err)
	}

	rc, err := reader.Open(t.Context(), "doc.md")
	if err != nil {
		t.Fatal(err)
	}
	if rc == nil {
		t.Fatal("Open returned nil ReadSeekCloser")
	}
	body, readErr := io.ReadAll(rc)
	closeErr := rc.Close()
	if readErr != nil || closeErr != nil || string(body) != "content" {
		t.Fatalf("Open read = (%q, readErr=%v, closeErr=%v)", body, readErr, closeErr)
	}

	// openWith propagates f.Stat error on an already-closed file handle.
	_, err = reader.openWith(t.Context(), "doc.md", func(p string) (*os.File, error) {
		f, openErr := os.Open(p)
		if openErr != nil {
			return nil, openErr
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
		return f, nil
	})
	if err == nil {
		t.Fatal("expected Stat error for closed file")
	}

	// checkFileReadable allows directories.
	dirInfo, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkFileReadable(".", dirInfo); err != nil {
		t.Fatalf("checkFileReadable(dir) = %v, want nil", err)
	}
}

func TestStatFileKindAndSkipped(t *testing.T) {
	root := t.TempDir()
	reader, err := Open(root, vaultconfig.Options{
		ServiceDir: "numen_svc",
		Ignore:     []string{"ignored_dir/"},
	})
	if err != nil {
		t.Fatal(err)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reader.StatFile(canceled, "note.md"); !errors.Is(err, context.Canceled) {
		t.Fatalf("StatFile(canceled) err = %v, want context.Canceled", err)
	}
	if _, err := reader.StatFile(t.Context(), "missing.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("StatFile(missing) err = %v, want fs.ErrNotExist", err)
	}
	if err := reader.getNotANoteError("../outside.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("getNotANoteError(outside) = %v, want fs.ErrNotExist", err)
	}
	if err := reader.getNotANoteError(".hidden/missing.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("getNotANoteError(missing ignored) = %v, want fs.ErrNotExist", err)
	}

	if !reader.isSkipped("numen_svc", "numen_svc") {
		t.Fatal("expected custom non-dot service dir to be skipped")
	}
	if !reader.isSkipped("ignored_dir", "ignored_dir") {
		t.Fatal("expected ignored dir to be skipped")
	}
	if reader.isSkipped("notes", "notes") {
		t.Fatal("expected regular dir not to be skipped")
	}

	if _, ok := reader.getKind("../escape.md"); ok {
		t.Fatal("expected getKind to reject escaping path")
	}
	if _, ok := reader.getKind("a/numen_svc/note.md"); ok {
		t.Fatal("expected getKind to reject file inside nested service dir")
	}
	if _, ok := reader.getKind("a/ignored_dir/note.md"); ok {
		t.Fatal("expected getKind to reject file inside nested ignored dir")
	}
	if kind, ok := reader.getKind("a/note.md"); !ok || kind != domain.KindNote {
		t.Fatalf("getKind(a/note.md) = (%q, %v), want (note, true)", kind, ok)
	}
}

func TestStatFileReportsAFileWhereAFolderOfThePathMustBeAsAFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "foo"), []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}

	_, err = reader.StatFile(t.Context(), "foo/bar.md")

	if !errors.Is(err, edit.ErrIsFolder) || !errors.Is(err, edit.ErrNotANote) {
		t.Fatalf("StatFile(under a file) err = %v, want edit.ErrIsFolder, an edit.ErrNotANote", err)
	}
}

func TestStatFileReportsAFolderAtThePathAsAFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}

	_, err = reader.StatFile(t.Context(), "Projects")

	if !errors.Is(err, edit.ErrIsFolder) || !errors.Is(err, edit.ErrNotANote) {
		t.Fatalf("StatFile(folder) err = %v, want edit.ErrIsFolder, an edit.ErrNotANote", err)
	}
}

func TestStatFileReportsAnIgnoredFolderAsNotANoteAndNotAFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Projects"), 0o700); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(root, vaultconfig.Options{Ignore: []string{"Projects"}})
	if err != nil {
		t.Fatal(err)
	}

	_, err = reader.StatFile(t.Context(), "Projects")

	if !errors.Is(err, edit.ErrNotANote) || errors.Is(err, edit.ErrIsFolder) {
		t.Fatalf("StatFile(ignored folder) err = %v, want edit.ErrNotANote only", err)
	}
}
