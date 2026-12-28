package note_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	pathpkg "path"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

type savingSources struct {
	note.SourcesUnder
	save func(context.Context) error
}

func (s savingSources) GetSourcesUnder(ctx context.Context, id domain.VaultID, path string) ([]domain.FileStat, error) {
	if err := s.save(ctx); err != nil {
		return nil, err
	}
	return s.SourcesUnder.GetSourcesUnder(ctx, id, path)
}

func TestRemoveCheckedFile_KeepsAnEditSavedWhileItLooksUpTheFile(t *testing.T) {
	t.Parallel()
	const path = "Map.md"
	c := openChangeFixture(t, map[string]string{path: "original"})
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	writer, err := writers.OpenNoteWriter(c.vault)
	if err != nil {
		t.Fatal(err)
	}
	baseline := domain.FileStat{Path: path, Hash: domain.HashContent([]byte("original"))}
	sources := savingSources{SourcesUnder: c.db.Chunks().Sources(), save: func(ctx context.Context) error {
		_, err := writer.Write(ctx, path, []byte("edited"), baseline)
		return err
	}}
	remove := note.NewRemove(writers, c.db.Notes().Queries(), sources, c.db.Chunks().Sources(), c.index, nil)
	checked := note.NewRemoveChecked(note.NewRemoveFile(&remove), vaultreader.Readers{})

	if _, err := checked.Execute(t.Context(), c.vault, path, &baseline); !errors.Is(err, edit.ErrStale) {
		t.Errorf("removing a changed file returned %v, want ErrStale", err)
	}
	if got := c.read(t, path); got != "edited" {
		t.Errorf("file = %q, want the edit", got)
	}
	if _, err := os.Stat(filepath.Join(c.vault.Path, note.TrashDir, path)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the trash path = %v, want no file", err)
	}
}

func TestMoveCheckedFile_KeepsTheBytesWhenBothSpellingsReachTheSameFile(t *testing.T) {
	t.Parallel()
	const from, to = "Report.md", "report.md"
	const content = "---\ntitle: Report\n---\n[[Report.md]]\n"
	c := openChangeFixture(t, map[string]string{from: content})
	target, err := os.Stat(filepath.Join(c.vault.Path, to))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("the vault filesystem distinguishes the two spellings")
	}
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.Stat(filepath.Join(c.vault.Path, from))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(source, target) {
		t.Skip("the two spellings resolve to separate files")
	}
	var shown []domain.Move
	deps := c.moveDeps()
	deps.Drawing = func(_ context.Context, _ domain.Vault, went domain.Move) error {
		shown = append(shown, went)
		return nil
	}
	move := note.NewMoveChecked(note.NewMoveFile(note.NewMove(deps), c.db.Chunks().Sources(), nil), vaultreader.Readers{})
	baseline := domain.FileStat{Path: to, Hash: domain.HashContent([]byte(content))}

	if count, err := move.Execute(t.Context(), c.vault, from, to, &baseline); err != nil || count != 1 {
		t.Fatalf("move returned count %d and error %v, want one file moved", count, err)
	}
	if got := c.read(t, to); got != content {
		t.Errorf("file = %q, want the original bytes %q", got, content)
	}
	if want := (domain.Move{From: from, To: to}); len(shown) != 1 || shown[0] != want {
		t.Errorf("the window was shown %+v, want %+v", shown, want)
	}
	entries, err := os.ReadDir(c.vault.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() == to {
			return
		}
	}
	t.Errorf("the vault still has no entry spelled %q", to)
}

func TestMoveCheckedFile_RequiresExistingAlias(t *testing.T) {
	t.Parallel()
	const from, to = "Report.md", "report.md"
	const content = "---\ntitle: Report\n---\nreport\n"
	c := openChangeFixture(t, map[string]string{from: content})
	_, err := os.Stat(filepath.Join(c.vault.Path, to))
	if err == nil {
		t.Skip("the vault filesystem aliases the two spellings")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), vaultreader.Readers{})
	baseline := domain.FileStat{Path: to, Hash: domain.HashContent([]byte(content))}

	if count, err := move.Execute(t.Context(), c.vault, from, to, &baseline); !errors.Is(err, fs.ErrNotExist) || count != 0 {
		t.Errorf("move returned count %d and error %v, want no move and ErrNotExist", count, err)
	}
	if got := c.read(t, from); got != content {
		t.Errorf("file = %q, want the original bytes %q", got, content)
	}
}

func TestMoveCheckedFile_RefusesASeparateFileAtTheDestination(t *testing.T) {
	t.Parallel()
	const from, to = "Report.md", "report.md"
	c := openChangeFixture(t, map[string]string{from: "source", to: "destination"})
	source, err := os.Stat(filepath.Join(c.vault.Path, from))
	if err != nil {
		t.Fatal(err)
	}
	target, err := os.Stat(filepath.Join(c.vault.Path, to))
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(source, target) {
		t.Skip("the vault filesystem aliases the two spellings")
	}
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), vaultreader.Readers{})
	baseline := domain.FileStat{Path: to, Hash: domain.HashContent([]byte("destination"))}

	if count, err := move.Execute(t.Context(), c.vault, from, to, &baseline); !errors.Is(err, vault.ErrAlreadyExists) || count != 0 {
		t.Errorf("move returned count %d and error %v, want no move and ErrAlreadyExists", count, err)
	}
	if got := c.read(t, from); got != "source" {
		t.Errorf("source = %q, want its own content", got)
	}
	if got := c.read(t, to); got != "destination" {
		t.Errorf("destination = %q, want its own content", got)
	}
}

func TestMoveCheckedFile_MovesAFileThatMatchesTheBaseline(t *testing.T) {
	t.Parallel()
	const from, to = "Maps/Delta.pdf", "Archive/Delta.pdf"
	c := openChangeFixture(t, map[string]string{from: "map"})
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), vaultreader.Readers{})
	baseline := domain.FileStat{Path: from, Hash: domain.HashContent([]byte("map"))}

	if count, err := move.Execute(t.Context(), c.vault, from, to, &baseline); err != nil || count != 1 {
		t.Fatalf("move returned count %d and error %v, want one file moved", count, err)
	}
	if got := c.read(t, to); got != "map" {
		t.Errorf("moved file = %q, want map", got)
	}
	if _, err := os.Stat(filepath.Join(c.vault.Path, from)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the old path = %v, want no file", err)
	}
}

func TestMoveCheckedFile_MovesAFolder(t *testing.T) {
	t.Parallel()
	for _, from := range []string{"Food", "Food/", "./Food"} {
		t.Run(from, func(t *testing.T) { checkFolderMove(t, from) })
	}
}

func checkFolderMove(t *testing.T, from string) {
	t.Helper()
	c := openChangeFixture(t, map[string]string{
		"Food/Shopping list.md": "milk",
		"Food/Drinks/Tea.md":    "green",
		"Foods/Other.md":        "fruit",
	})
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), vaultreader.Readers{})

	count, err := move.Execute(t.Context(), c.vault, from, "Meals", nil)

	if err != nil || count != 2 {
		t.Fatalf("move returned count %d and error %v, want two files moved", count, err)
	}
	if got := c.read(t, "Meals/Shopping list.md"); got != "milk" {
		t.Errorf("shopping list = %q, want milk", got)
	}
	if got := c.read(t, "Meals/Drinks/Tea.md"); got != "green" {
		t.Errorf("tea note = %q, want green", got)
	}
	if _, err := os.Stat(filepath.Join(c.vault.Path, "Food")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the old folder = %v, want no folder", err)
	}
	found, err := c.db.Chunks().Sources().GetSourcesUnder(t.Context(), c.vault.ID, "Meals")
	if err != nil || len(found) != 2 {
		t.Errorf("indexed files at the destination = %v, %v, want two files", found, err)
	}
	if got := c.read(t, "Foods/Other.md"); got != "fruit" {
		t.Errorf("other note = %q, want fruit", got)
	}
}

func TestMoveCheckedFile_RefusesAnInvalidPath(t *testing.T) {
	t.Parallel()
	const original = "Food/Shopping list.md"
	c := openChangeFixture(t, map[string]string{original: "milk"})
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), vaultreader.Readers{})

	count, err := move.Execute(t.Context(), c.vault, "\x00/../Food", "Meals", nil)

	if count != 0 || !errors.Is(err, edit.ErrNotExist) {
		t.Fatalf("move returned count %d and error %v, want no move and ErrNotExist", count, err)
	}
	if got := c.read(t, original); got != "milk" {
		t.Errorf("shopping list = %q, want milk", got)
	}
}

func TestMoveCheckedFile_RefusesAnAliasOfAFolder(t *testing.T) {
	t.Parallel()
	for _, example := range []struct{ original, alias string }{
		{"Food", "food"},
		{"Food/Drinks", "food/Drinks"},
		{"Café", "Cafe\u0301"},
	} {
		t.Run(example.alias, func(t *testing.T) { checkFolderAlias(t, example.original, example.alias) })
	}
}

func checkFolderAlias(t *testing.T, original, alias string) {
	t.Helper()
	const name = "List.md"
	const content = "milk"
	c := openChangeFixture(t, map[string]string{pathpkg.Join(original, name): content})
	readers := vaultreader.Readers{}
	reader, err := readers.Open(c.vault)
	if err != nil {
		t.Fatal(err)
	}
	var path string
	if err := reader.WalkFiles(t.Context(), func(stat domain.FileStat) error {
		path = stat.Path
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if path == "" {
		t.Fatal("note missing from vault walk")
	}
	folder := pathpkg.Dir(path)
	if folder == alias {
		alias = original
	}
	aliasPath := filepath.Join(c.vault.Path, filepath.FromSlash(pathpkg.Join(alias, name)))
	if _, err := os.Stat(aliasPath); errors.Is(err, fs.ErrNotExist) {
		t.Skip("the filesystem distinguishes these spellings")
	} else if err != nil {
		t.Fatal(err)
	}
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), readers)

	count, err := move.Execute(t.Context(), c.vault, alias, "Meals", nil)

	if count != 0 || !errors.Is(err, edit.ErrNotANote) {
		t.Errorf("move returned count %d and error %v, want no move and ErrNotANote", count, err)
	}
	if got := c.read(t, path); got != content {
		t.Errorf("original note = %q, want %q", got, content)
	}
	if _, err := os.Stat(filepath.Join(c.vault.Path, "Meals")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the destination folder = %v, want no folder", err)
	}
	found, err := c.db.Chunks().Sources().GetSourcesUnder(t.Context(), c.vault.ID, folder)
	if err != nil || len(found) != 1 || found[0].Path != path {
		t.Errorf("indexed files at the source = %v, %v, want the original path", found, err)
	}
}

func TestMoveCheckedFile_MovesAnEmptyFolder(t *testing.T) {
	t.Parallel()
	for _, from := range []string{"Food", "./Food/Drinks/"} {
		t.Run(from, func(t *testing.T) { checkEmptyFolderMove(t, from) })
	}
}

func checkEmptyFolderMove(t *testing.T, source string) {
	t.Helper()
	c := openChangeFixture(t, nil)
	from := filepath.Join(c.vault.Path, filepath.FromSlash(pathpkg.Clean(source)))
	if err := os.MkdirAll(from, 0o755); err != nil {
		t.Fatal(err)
	}
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), vaultreader.Readers{})

	count, err := move.Execute(t.Context(), c.vault, source, "Meals", nil)

	if err != nil || count != 0 {
		t.Fatalf("move returned count %d and error %v, want empty folder moved", count, err)
	}
	if _, err := os.Stat(from); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the old folder = %v, want no folder", err)
	}
	if info, err := os.Stat(filepath.Join(c.vault.Path, "Meals")); err != nil || !info.IsDir() {
		t.Errorf("stat of the new folder = %v, %v, want a folder", info, err)
	}
}

func TestMoveCheckedFile_RefusesAnIgnoredFile(t *testing.T) {
	t.Parallel()
	const path = ".shopping.md"
	const content = "milk"
	c := openChangeFixture(t, map[string]string{path: content})
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), vaultreader.Readers{})

	count, err := move.Execute(t.Context(), c.vault, path, "Shopping.md", nil)

	if count != 0 || !errors.Is(err, edit.ErrNotANote) {
		t.Fatalf("move returned count %d and error %v, want no move and ErrNotANote", count, err)
	}
	if got := c.read(t, path); got != content {
		t.Errorf("shopping list = %q, want %q", got, content)
	}
}

func TestMoveCheckedFile_RefusesAFolderForAFileBaseline(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{
		"Food/Shopping list.md": "milk",
		"Food/Drinks/Tea.md":    "green",
	})
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), vaultreader.Readers{})
	baseline := domain.FileStat{Path: "Food", Hash: domain.HashContent([]byte("original file"))}

	count, err := move.Execute(t.Context(), c.vault, "Food", "Meals", &baseline)

	if count != 0 || !errors.Is(err, edit.ErrNotANote) {
		t.Fatalf("move returned count %d and error %v, want no move and ErrNotANote", count, err)
	}
	if got := c.read(t, "Food/Shopping list.md"); got != "milk" {
		t.Errorf("shopping list = %q, want milk", got)
	}
}

func TestRemoveCheckedFile_RefusesAFolder(t *testing.T) {
	t.Parallel()
	const path = "Food/Shopping list.md"
	c := openChangeFixture(t, map[string]string{path: "milk"})
	remove := c.remove()
	checked := note.NewRemoveChecked(note.NewRemoveFile(&remove), vaultreader.Readers{})

	count, err := checked.Execute(t.Context(), c.vault, "Food", nil)

	if count != 0 || !errors.Is(err, edit.ErrNotANote) {
		t.Fatalf("remove returned count %d and error %v, want no removal and ErrNotANote", count, err)
	}
	if got := c.read(t, path); got != "milk" {
		t.Errorf("shopping list = %q, want milk", got)
	}
}

func TestACheckedChangeOfAMissingOrChangedFileIsRefused(t *testing.T) {
	t.Parallel()
	const path = "Maps/Delta.pdf"
	c := openChangeFixture(t, map[string]string{path: "now"})
	move := note.NewMoveChecked(note.NewMoveFile(c.move(), c.db.Chunks().Sources(), nil), vaultreader.Readers{})
	removeNote := c.remove()
	remove := note.NewRemoveChecked(note.NewRemoveFile(&removeNote), vaultreader.Readers{})
	stale := &domain.FileStat{Path: path, Hash: domain.HashContent([]byte("then"))}

	for _, test := range []struct {
		path     string
		baseline *domain.FileStat
		want     error
	}{
		{path: "Gone.pdf", want: fs.ErrNotExist},
		{path: path, baseline: stale, want: edit.ErrStale},
	} {
		if _, err := move.Execute(t.Context(), c.vault, test.path, "B.pdf", test.baseline); !errors.Is(err, test.want) {
			t.Errorf("a move of %s was %v, want %v", test.path, err, test.want)
		}
		if _, err := remove.Execute(t.Context(), c.vault, test.path, test.baseline); !errors.Is(err, test.want) {
			t.Errorf("a removal of %s was %v, want %v", test.path, err, test.want)
		}
	}
	if got := c.read(t, path); got != "now" {
		t.Errorf("a refused change left %q", got)
	}
}

func TestRemoveCheckedFile_KeepsBothCopiesInTheTrash(t *testing.T) {
	t.Parallel()
	const path = "Maps/Delta.pdf"
	c := openChangeFixture(t, map[string]string{path: "current", ".trash/" + path: "earlier"})
	remove := c.remove()
	checked := note.NewRemoveChecked(note.NewRemoveFile(&remove), vaultreader.Readers{})
	baseline := domain.FileStat{Path: path, Hash: domain.HashContent([]byte("current"))}

	count, err := checked.Execute(t.Context(), c.vault, path, &baseline)

	if err != nil || count != 1 {
		t.Fatalf("remove returned %d, %v, want one file", count, err)
	}
	if got := c.read(t, ".trash/"+path); got != "earlier" {
		t.Errorf("the earlier copy is %q", got)
	}
	if got := c.read(t, ".trash/Maps/Delta-2.pdf"); got != "current" {
		t.Errorf("the removed copy is %q", got)
	}
	if _, err := os.Stat(filepath.Join(c.vault.Path, path)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("stat of the old path = %v, want no file", err)
	}
}
