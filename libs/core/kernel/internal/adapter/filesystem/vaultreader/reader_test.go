package vaultreader_test

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"

	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
	"github.com/jiva-studio/numen/libs/shared/note/ulid"
)

func walkPaths(t *testing.T, root string) []string {
	t.Helper()
	src, err := vaultreader.Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := src.WalkFiles(t.Context(), func(r domain.FileStat) error {
		got = append(got, r.Path)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	return got
}

// TestWalkReportsEverySourceAndNothingElse. A walk reports every regular file
// of the vault, whatever its type, and no others: the note in the hidden folder
// and the service folder are the vault's and not the application's to index.
func TestWalkReportsEverySourceAndNothingElse(t *testing.T) {
	got := walkPaths(t, vaulttest.CreateVaultDir(t))
	want := []string{
		"Thermodynamics.md",
		"assets/llama.png",
		"assets/paper.pdf",
		"cards/Animal.md",
		"cards/Animals.md",
		"cards/Term.md",
		"cards/crlf-deck.md",
		"cards/empty-deck.md",
		"cards/fieldless-card-model.md",
		"daily/2026-08-15.md",
		"edge/broken-frontmatter.md",
		"edge/broken-links.md",
		"edge/code-fence.md",
		"edge/crlf.md",
		"edge/unicode.md",
		"notes/Entropy.md",
	}
	if !slices.Equal(got, want) {
		t.Errorf("walk found\n  %v\nwant\n  %v", got, want)
	}
}

func walkKinds(t *testing.T, root string, opts vaultconfig.Options) map[string]domain.SourceKind {
	t.Helper()
	src, err := vaultreader.Open(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]domain.SourceKind{}
	if err := src.WalkFiles(t.Context(), func(r domain.FileStat) error {
		got[r.Path] = r.Kind
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return got
}

// TestWalkReturnsWhichKindEachSourceIs checks that a walk reports each source's
// kind, so a file that is not a note is never passed to the markdown parser.
func TestWalkReturnsWhichKindEachSourceIs(t *testing.T) {
	root := vaulttest.CopyVault(t)
	vaulttest.WriteBook(t, root, "library/A Book.epub")

	kinds := walkKinds(t, root, vaultconfig.Options{})

	if got := kinds["library/A Book.epub"]; got != domain.KindFile {
		t.Errorf("the book walked as %q", got)
	}
	if got := kinds["notes/Entropy.md"]; got != domain.KindNote {
		t.Errorf("the note walked as %q", got)
	}
	notes := 0
	for _, kind := range kinds {
		if kind == domain.KindNote {
			notes++
		}
	}
	if notes != 14 {
		t.Errorf("walked %d notes, want the 14 the fixture holds", notes)
	}
}

// TestAFileOfAnyFormatIsAFile. The core reads no file format, so every regular
// file that is not a note is walked and stated as a file.
func TestAFileOfAnyFormatIsAFile(t *testing.T) {
	root := vaulttest.CopyVault(t)
	scanned := "assets/scan.sample"
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(scanned)), []byte("pixels"), 0o644); err != nil {
		t.Fatal(err)
	}

	if kind := walkKinds(t, root, vaultconfig.Options{})[scanned]; kind != domain.KindFile {
		t.Errorf("walk reported the file as %q", kind)
	}

	src, err := vaultreader.Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if ref, err := src.StatFile(t.Context(), scanned); err != nil || ref.Kind != domain.KindFile {
		t.Errorf("stat of the file gave %+v, %v", ref, err)
	}
}

// TestStatDoesNotSayABookIsGone. A refresh reads fs.ErrNotExist as "the file was
// removed", so a book the vault holds has to stat like the note beside it.
func TestStatDoesNotSayABookIsMissing(t *testing.T) {
	root := vaulttest.CopyVault(t)
	vaulttest.WriteBook(t, root, "library/A Book.epub")

	src, err := vaultreader.Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := src.StatFile(t.Context(), "library/A Book.epub")
	if err != nil {
		t.Fatalf("stat of a book the vault holds: %v", err)
	}
	if ref.Kind != domain.KindFile {
		t.Errorf("stat says the book is %q", ref.Kind)
	}
	if ref.Size <= 0 || ref.ModTime.IsZero() {
		t.Errorf("stat gave %+v", ref)
	}
	if _, err := src.Read(t.Context(), "library/A Book.epub"); err != nil {
		t.Errorf("read of a book the vault holds: %v", err)
	}
}

// TestABookInAHiddenFolderIsNotASourceEither checks that one set of rules applies to every
// kind: what the vault excludes is excluded whatever it contains.
func TestABookInAHiddenFolderIsNotASourceEither(t *testing.T) {
	root := vaulttest.CopyVault(t)
	vaulttest.WriteBook(t, root, ".obsidian/A Book.epub")

	kinds := walkKinds(t, root, vaultconfig.Options{})
	if kind, found := kinds[".obsidian/A Book.epub"]; found {
		t.Errorf("walk reported a book from a hidden folder as %q", kind)
	}

	src, err := vaultreader.Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.StatFile(t.Context(), ".obsidian/A Book.epub"); !errors.Is(err, edit.ErrNotANote) {
		t.Errorf("stat gave %v, want ErrNotANote", err)
	}
}

func TestWalkSkipsTheServiceFolderAndOtherToolsFolders(t *testing.T) {
	for _, p := range walkPaths(t, vaulttest.CreateVaultDir(t)) {
		if p[0] == '.' {
			t.Errorf("walk reported %q from a hidden folder", p)
		}
	}
}

// A vault at the root of a drive has folders the user cannot list, such as
// lost+found on ext4 or System Volume Information on NTFS.
func TestWalkSkipsAnUnreadableFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("chmod 000 does not deny read on Windows or as root")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Entropy.md"), []byte("# Entropy\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(root, "lost+found")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(locked, 0o755); err != nil {
			t.Error(err)
		}
	})
	reader, err := vaultreader.Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	err = reader.WalkFiles(t.Context(), func(s domain.FileStat) error {
		found = append(found, s.Path)
		return nil
	})
	if err != nil {
		t.Errorf("one unreadable folder ended the walk: %v", err)
	}
	if !slices.Equal(found, []string{"Entropy.md"}) {
		t.Errorf("walk found %v, want [Entropy.md]", found)
	}
}

func TestWalkPathsAreRelativeAndSlashed(t *testing.T) {
	// The index describes the same note on every platform, so a walk may not
	// leak an absolute path or a backslash into it.
	for _, p := range walkPaths(t, vaulttest.CreateVaultDir(t)) {
		if filepath.IsAbs(p) {
			t.Errorf("%q is absolute", p)
		}
		for _, r := range p {
			if r == '\\' {
				t.Errorf("%q contains a backslash", p)
			}
		}
	}
}

func TestWalkReportsSizeAndTime(t *testing.T) {
	src, err := vaultreader.Open(vaulttest.CreateVaultDir(t), vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := src.WalkFiles(t.Context(), func(r domain.FileStat) error {
		if r.Size <= 0 {
			t.Errorf("%s has size %d", r.Path, r.Size)
		}
		if r.ModTime.IsZero() {
			t.Errorf("%s has no modification time", r.Path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func listNames(t *testing.T, src *vaultreader.VaultReader, folder string) []string {
	t.Helper()
	entries, err := src.List(t.Context(), folder)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	return names
}

// A listing contains every file of the folder and every folder under it, and what
// the vault excludes is omitted. Folders come first, and names are compared
// case-insensitively.
func TestAListingIsOrderedAndPreservesTheHiddenOut(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{
		"alpha/Entropy.md":       "# Entropy\n",
		"Zulu/Heat.md":           "# Heat\n",
		"Banana.md":              "# Banana\n",
		".secret.md":             "# Secret\n",
		".obsidian/workspace.md": "{}\n",
	})
	vaulttest.PlaceFile(t, v.Path, "apple.txt")

	src, err := vaultreader.Open(v.Path, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"alpha", "Zulu", "apple.txt", "Banana.md"}
	if got := listNames(t, src, ""); !slices.Equal(got, want) {
		t.Errorf("the root listed as\n  %v\nwant\n  %v", got, want)
	}
}

// A listing reports each file's kind: a note or a file. A folder has no kind
// and is listed by a listing of its own.
func TestAListingReturnsWhatEachEntryIs(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{
		"library/Notes.md":      "# Notes\n",
		"library/deeper/Old.md": "# Old\n",
	})
	vaulttest.PlaceFile(t, v.Path, "library/A Book.epub")
	vaulttest.PlaceFile(t, v.Path, "library/scan.png")

	src, err := vaultreader.Open(v.Path, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := src.List(t.Context(), "library")
	if err != nil {
		t.Fatal(err)
	}

	for i := range entries {
		entries[i].ModTime = time.Time{}
	}
	want := []domain.Entry{
		{Path: "library/deeper", Name: "deeper", IsFolder: true},
		{Path: "library/A Book.epub", Name: "A Book.epub", Kind: domain.KindFile},
		{Path: "library/Notes.md", Name: "Notes.md", Kind: domain.KindNote},
		{Path: "library/scan.png", Name: "scan.png", Kind: domain.KindFile},
	}
	if !slices.Equal(entries, want) {
		t.Errorf("listed %+v, want %+v", entries, want)
	}
}

// The service folder's name is a setting, and a listing leaves it out whether
// the name begins with a dot or not.
func TestAListingPreservesTheServiceFolderOut(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"Entropy.md": "# Entropy\n"})
	vaulttest.PlaceFile(t, v.Path, "store/state.json")

	src, err := vaultreader.Open(v.Path, vaultconfig.Options{ServiceDir: "store"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Entropy.md"}
	if got := listNames(t, src, ""); !slices.Equal(got, want) {
		t.Errorf("the root listed as\n  %v\nwant\n  %v", got, want)
	}
}

// A path that leaves the vault fails, and a folder that is not there is
// answered as what it is.
func TestAListingOfWhatTheVaultHasNotIsRefused(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{
		"Entropy.md":   "# Entropy\n",
		"Notes.txt":    "a list\n",
		"physics/x.md": "# X\n",
	})
	src, err := vaultreader.Open(v.Path, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}

	for _, folder := range []string{"../", "notes/../../elsewhere"} {
		if _, err := src.List(t.Context(), folder); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("list %q: want ErrOutside, got %v", folder, err)
		}
	}
	if _, err := src.List(t.Context(), "nowhere"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("list of a folder that is not there: want fs.ErrNotExist, got %v", err)
	}
	// A listing is of a folder. A path holding a file of any kind holds none.
	for _, folder := range []string{"Entropy.md", "Notes.txt", "physics/x.md"} {
		if _, err := src.List(t.Context(), folder); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("list of the file at %q: want fs.ErrNotExist, got %v", folder, err)
		}
	}
	if _, err := src.List(t.Context(), vaultconfig.DefaultServiceDir); err == nil {
		t.Error("the service folder was listed")
	}
}

func TestOpenRejectsWhatIsNotAFolder(t *testing.T) {
	if _, err := vaultreader.Open(filepath.Join(vaulttest.CreateVaultDir(t), "Thermodynamics.md"), vaultconfig.Options{}); err == nil {
		t.Error("a file was accepted as a vault")
	}
	if _, err := vaultreader.Open(filepath.Join(t.TempDir(), "nope"), vaultconfig.Options{}); err == nil {
		t.Error("a missing folder was accepted as a vault")
	}
}

func TestReadReturnsTheFile(t *testing.T) {
	src, err := vaultreader.Open(vaulttest.CreateVaultDir(t), vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := src.Read(t.Context(), "notes/Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 {
		t.Error("read returned nothing")
	}
}

// TestANoteOverTheBoundIsNotRead. The bound is on the scan as much as on a
// write: a file over it is a file the vault does not hold as a note, and its
// bytes are never in memory. A book is left to the caller reading it.
func TestANoteOverTheBoundIsNotRead(t *testing.T) {
	root := t.TempDir()
	big := make([]byte, 64)
	if err := os.WriteFile(filepath.Join(root, "huge.md"), big, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "paper.pdf"), big, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "small.md"), []byte("# note\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	src, err := vaultreader.Open(root, vaultconfig.Options{MaxNoteBytes: 32})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Read(t.Context(), "huge.md"); !errors.Is(err, edit.ErrNotANote) {
		t.Errorf("read huge.md: %v, want ErrNotANote", err)
	}
	if _, err := src.Read(t.Context(), "small.md"); err != nil {
		t.Errorf("read small.md: %v", err)
	}
	if _, err := src.Read(t.Context(), "paper.pdf"); err != nil {
		t.Errorf("read paper.pdf: %v", err)
	}
}

func TestOpenDoesNotWriteIntoTheFolder(t *testing.T) {
	// Scanning a folder and adding a vault are different acts, and only the
	// second may write.
	dir := t.TempDir()
	if _, err := vaultreader.Open(dir, vaultconfig.Options{}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("opening a folder created %v", entries)
	}
}

func TestInitializeProducesAnIdentityOnceAndKeepsIt(t *testing.T) {
	dir := t.TempDir()

	first, err := vaultconfig.Initialize(dir, "", testsupport.GetEpoch())
	if err != nil {
		t.Fatal(err)
	}
	if !ulid.IsValid(first.ID) {
		t.Fatalf("identity %q is not a ULID", first.ID)
	}
	if first.Version != 1 {
		t.Errorf("format version = %d", first.Version)
	}

	// Re-adding a vault must not mint a new identity: every row in the index
	// points at the old one.
	second, err := vaultconfig.Initialize(dir, "", testsupport.GetMachine().Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID {
		t.Errorf("identity changed from %s to %s", first.ID, second.ID)
	}
}

func TestInitializeWritesOnlyIntoTheServiceFolder(t *testing.T) {
	dir := t.TempDir()
	if _, err := vaultconfig.Initialize(dir, "", testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != vaultconfig.DefaultServiceDir {
		t.Errorf("initialize touched %v, want only %s", entries, vaultconfig.DefaultServiceDir)
	}
}

func TestServiceFolderNameIsASetting(t *testing.T) {
	dir := t.TempDir()
	if _, err := vaultconfig.Initialize(dir, "_numen", testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "_numen", "config.json")); err != nil {
		t.Errorf("configured service folder not used: %v", err)
	}
}

func TestReadConfigDistinguishesMissingFromCorrupt(t *testing.T) {
	dir := t.TempDir()
	if _, err := vaultconfig.ReadConfig(dir, ""); !errors.Is(err, vaultconfig.ErrNotAVault) {
		t.Errorf("missing configuration gave %v, want ErrNotAVault", err)
	}

	svc := filepath.Join(dir, vaultconfig.DefaultServiceDir)
	if err := os.MkdirAll(svc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(svc, "config.json"), []byte(`{"v":1,"id":"nonsense"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// A corrupt identity is not "no vault here": treating it as absent would
	// mint a second identity for a vault that already has one.
	err := func() error { _, e := vaultconfig.ReadConfig(dir, ""); return e }()
	if err == nil || errors.Is(err, vaultconfig.ErrNotAVault) {
		t.Errorf("corrupt identity gave %v", err)
	}
	if !errors.Is(err, ulid.ErrInvalid) {
		t.Errorf("error does not say what is wrong: %v", err)
	}
}

func TestANoteIsAMarkdownFile(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.md", "b.markdown", "c.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("# x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	want := map[string]domain.SourceKind{"a.md": domain.KindNote, "b.markdown": domain.KindFile, "c.txt": domain.KindFile}
	if got := walkKinds(t, dir, vaultconfig.Options{}); !maps.Equal(got, want) {
		t.Errorf("the walk found %v, want %v", got, want)
	}
}

func TestWalk_SkipsConfiguredServiceDirWithoutDot(t *testing.T) {
	// The name is a setting, so a service folder is skipped by the name it was
	// configured under and not by a leading dot.
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "_numen"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "_numen", "notes.md"), []byte("# ours\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "real.md"), []byte("# theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := walkWithOptions(t, dir, vaultconfig.Options{ServiceDir: "_numen"})
	if !slices.Equal(got, []string{"real.md"}) {
		t.Errorf("walk found %v, want [real.md]", got)
	}
}

// Containment compares the service folder's name case-insensitively, because
// that is how macOS and Windows open it. A walk compares it the same way, so a
// file the walk reports is a file the vault will serve.
func TestTheServiceFolderIsSkippedInWhateverCaseItIsSpelled(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "_NUMEN"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "_NUMEN", "notes.md"), []byte("# ours\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "real.md"), []byte("# theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := vaultconfig.Options{ServiceDir: "_numen"}
	if got := walkWithOptions(t, dir, opts); !slices.Equal(got, []string{"real.md"}) {
		t.Errorf("walk found %v, want [real.md]", got)
	}
	src, err := vaultreader.Open(dir, opts)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Read(t.Context(), "_NUMEN/notes.md"); err == nil {
		t.Error("the application's folder was read as the vault's")
	}
}

func walkWithOptions(t *testing.T, root string, opts vaultconfig.Options) []string {
	t.Helper()
	src, err := vaultreader.Open(root, opts)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := src.WalkFiles(t.Context(), func(r domain.FileStat) error {
		got = append(got, r.Path)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	return got
}

// A path that leaves the vault fails, dot-dots and all.
func TestAPathThatPreservesTheVaultIsRefused(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("not yours"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(outside, "vault")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	reader, err := vaultreader.Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"../secret.md",
		"notes/../../secret.md",
		"./notes/../../secret.md",
	} {
		if _, err := reader.Read(t.Context(), path); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("read %q: want ErrOutside, got %v", path, err)
		}
		if _, err := reader.StatFile(t.Context(), path); err == nil {
			t.Errorf("stat %q: want an error", path)
		}
	}
}

// Writing is a thing only a note is open to. The vault holds a book and an
// attachment, and neither is a file this application puts bytes into.
func TestOnlyANoteIsSavedTo(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{".git/config", "photo.png", "library/A Book.epub", "notes/keep.md"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, path), []byte("theirs"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writer, err := vaultwriter.OpenForWriting(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{".git/config", "photo.png", "library/A Book.epub"} {
		if _, err := writer.Write(t.Context(), path, []byte("mine"), domain.FileStat{}); !errors.Is(err, edit.ErrNotANote) {
			t.Errorf("write %s: want ErrNotANote, got %v", path, err)
		}
		retained, retainedErr := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if retainedErr != nil {
			t.Fatal(retainedErr)
		}
		if string(retained) != "theirs" {
			t.Errorf("%s was written to anyway", path)
		}
	}

	if _, err := writer.Write(t.Context(), "notes/keep.md", []byte("mine"), domain.FileStat{}); err != nil {
		t.Errorf("a note is still writable: %v", err)
	}
}

// A folder inside the vault may be a link to a location outside it, and a write
// through it lands outside. The text of the path does not reveal this.
func TestAWriteDoesNotFollowALinkOutOfTheVault(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("not yours"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "linked")); err != nil {
		t.Skipf("this filesystem does not do symlinks: %v", err)
	}
	writer, err := vaultwriter.OpenForWriting(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := writer.Write(t.Context(), "linked/secret.md", []byte("mine"), domain.FileStat{}); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("want ErrOutside, got %v", err)
	}
	retained, retainedErr := os.ReadFile(filepath.Join(outside, "secret.md"))
	if retainedErr != nil {
		t.Fatal(retainedErr)
	}
	if string(retained) != "not yours" {
		t.Error("a file outside the vault was written")
	}
}

func TestAListingReturnsWhenEachFileWasModified(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{
		"library/Old.md": "# Old\n",
		"library/New.md": "# New\n",
	})
	vaulttest.PlaceFile(t, v.Path, "library/scan.png")
	older := time.Date(2024, 3, 9, 8, 7, 6, 0, time.UTC)
	newer := time.Date(2025, 11, 2, 10, 30, 0, 0, time.UTC)
	for name, at := range map[string]time.Time{"Old.md": older, "New.md": newer, "scan.png": older} {
		if err := os.Chtimes(filepath.Join(v.Path, "library", name), at, at); err != nil {
			t.Fatal(err)
		}
	}

	src, err := vaultreader.Open(v.Path, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := src.List(t.Context(), "library")
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]time.Time{}
	for _, e := range entries {
		got[e.Name] = e.ModTime
	}
	want := map[string]time.Time{"Old.md": older, "New.md": newer, "scan.png": older}
	if !maps.EqualFunc(got, want, time.Time.Equal) {
		t.Errorf("modification times %v, want %v", got, want)
	}
}

func TestAListingReturnsTheOwnModificationTimeOfAFolder(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"library/deeper/Old.md": "# Old\n"})
	at := time.Date(2023, 6, 1, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(v.Path, "library", "deeper"), at, at); err != nil {
		t.Fatal(err)
	}

	src, err := vaultreader.Open(v.Path, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := src.List(t.Context(), "library")
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 || !entries[0].IsFolder {
		t.Fatalf("listed %+v, want the one folder", entries)
	}
	if !entries[0].ModTime.Equal(at) {
		t.Errorf("the folder was modified %v, want %v", entries[0].ModTime, at)
	}
}
