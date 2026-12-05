package editor_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/naming"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// The window renames a note and takes one out of the vault. What the vault
// answers is what the window has to be able to say about either.

func isGone(t *testing.T, root, path string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
	return os.IsNotExist(err)
}

func waitForScan(t *testing.T, f *going) {
	t.Helper()
	testsupport.WaitFor(t, editor.SessionOf(t, f.installation).Runtime.IsReady)
}

// TestRenamingWritesTheNoteAndMovesTheFile. A note is shown by its title, so
// the title is what is written, and the file follows it.
func TestRenamingWritesTheNoteAndMovesTheFile(t *testing.T) {
	f := openWindow(t, nil, map[string]string{
		"Old.md": "---\ntitle: Old\n---\n\n# Old\n",
	})

	answer, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
		Path: "Old.md", Title: "Entropy",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the rename failed: %v", code)
	}
	if path := answer.Msg.GetPath(); path != "Entropy.md" {
		t.Fatalf("the note is filed at %q", path)
	}
	if title := answer.Msg.GetTitle(); title != "Entropy" {
		t.Errorf("the note is called %q", title)
	}
	if delta := answer.Msg.GetNameSource(); delta != v1.NameSource_NAME_SOURCE_FRONTMATTER {
		t.Errorf("the frontmatter named the note and the answer says %v", delta)
	}
	moved := answer.Msg.GetMoveResult()
	if moved.GetFrom() != "Old.md" || moved.GetTo() != "Entropy.md" {
		t.Errorf("what the file did came back as %+v", moved)
	}
	if !isGone(t, f.root, "Old.md") {
		t.Error("the note is still filed under the name it had")
	}
	if now := fileAt(t, f.root, "Entropy.md"); !strings.Contains(now, "title: Entropy") {
		t.Errorf("the title was not written:\n%s", now)
	}
}

// TestTheWindowRenamesTheWayTheSettingsSay. The palette and the plex menu both
// request a rename by title, and the file tree requests a move. The window
// applies the one setting to all three.
func TestTheWindowRenamesTheWayTheSettingsSay(t *testing.T) {
	for name, c := range map[string]struct {
		sync   naming.SyncTitleAndFilename
		posVal string
		called string
	}{
		"one name":   {sync: true, posVal: "Disorder.md", called: "Warmth"},
		"told apart": {sync: false, posVal: "Entropy.md", called: "Heat"},
	} {
		t.Run(name, func(t *testing.T) {
			f := opening(t, nil, map[string]string{
				"Entropy.md": "---\ntitle: Entropy\n---\nA measure.\n",
				"Heat.md":    "---\ntitle: Heat\n---\nA measure.\n",
			}, c.sync)
			waitForScan(t, f)

			// The palette and the plex menu: a title, and the file follows it
			// where the two are one name.
			renamed, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
				Path: "Entropy.md", Title: "Disorder",
			}))
			if err != nil {
				t.Fatal(err)
			}
			if got := renamed.Msg.GetPath(); got != c.posVal {
				t.Errorf("the note is filed at %q", got)
			}

			// The file tree: a name, and the note is called by it where the two
			// are one name.
			if _, err := f.client.MoveFile(t.Context(), connect.NewRequest(&v1.MoveFileRequest{
				From: "Heat.md", To: "Warmth.md",
			})); err != nil {
				t.Fatal(err)
			}
			if !isGone(t, f.root, "Heat.md") {
				t.Error("the file is still filed under the name it had")
			}
			want := "title: " + c.called
			if now := fileAt(t, f.root, "Warmth.md"); !strings.Contains(now, want) {
				t.Errorf("want %q in\n%s", want, now)
			}
		})
	}
}

func oneName(t *testing.T, f *going, preserved bool) error {
	t.Helper()
	_, err := f.configuring.WriteSettings(t.Context(), connect.NewRequest(&v1.WriteSettingsRequest{
		Settings: []*v1.Setting{
			{KeyPath: []string{"app", "naming", "syncTitleAndFilename"}, Value: fmt.Sprint(preserved)},
		},
	}))
	return err
}

// TestRenameNote_UsesSettingChangedSinceLaunch. The palette turns it, the
// file is written, and the rename after it reads what was written. Nothing is
// launched again in between.
func TestRenameNote_UsesSettingChangedSinceLaunch(t *testing.T) {
	f := opening(t, nil, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\nA measure.\n",
		"Heat.md":    "---\ntitle: Heat\n---\nA measure.\n",
	}, true)
	waitForScan(t, f)

	if getSetting(t, f, "app", "naming", "syncTitleAndFilename") != true {
		t.Fatal("an installation nobody has configured tells the two apart")
	}

	if err := oneName(t, f, false); err != nil {
		t.Fatal(err)
	}

	// Read back through the same window, and then acted on by a rename.
	if getSetting(t, f, "app", "naming", "syncTitleAndFilename") != false {
		t.Error("the setting was turned and the window still says one name")
	}

	renamed, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
		Path: "Entropy.md", Title: "Disorder",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if got := renamed.Msg.GetPath(); got != "Entropy.md" {
		t.Errorf("the file moved to %q under a setting that was turned off", got)
	}
	if _, err := f.client.MoveFile(t.Context(), connect.NewRequest(&v1.MoveFileRequest{
		From: "Heat.md", To: "Warmth.md",
	})); err != nil {
		t.Fatal(err)
	}
	if now := fileAt(t, f.root, "Warmth.md"); !strings.Contains(now, "title: Heat") {
		t.Errorf("the note was called by its file under a setting that was turned off:\n%s", now)
	}
}

// The setting is written in place; every other byte of the file is preserved.
func TestTurningTheSettingPreservesTheRestOfTheFileAlone(t *testing.T) {
	f := opening(t, nil, nil, true)
	path := filepath.Join(filepath.Dir(f.settings), "numen.json")
	if err := os.WriteFile(path, []byte("{\n  \"app\": {\"appearance\": {\"textScale\": 1.5}}\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := oneName(t, f, false); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"textScale": 1.5`) {
		t.Errorf("what the user typed was rewritten:\n%s", raw)
	}
	if !strings.Contains(string(raw), `"syncTitleAndFilename": false`) {
		t.Errorf("the setting is not in the file:\n%s", raw)
	}
}

// TestRenamingLeavesALinkThatMeansAnotherNoteNow. Two notes under one name is a
// conflict for the user to resolve; a link that resolves is not rewritten.
func TestRenamingPreservesALinkThatMeansAnotherNoteNow(t *testing.T) {
	const heat = "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n\n# Heat\n"
	f := openWindow(t, nil, map[string]string{
		"Entropy.md":         "# Entropy\n",
		"physics/Entropy.md": "# Entropy\n",
		"Heat.md":            heat,
	})
	waitForScan(t, f)

	answer, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
		Path: "Entropy.md", Title: "Thermodynamics",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the rename failed: %v", code)
	}
	if repaired := answer.Msg.GetMoveResult().GetRepairedNotes(); len(repaired) != 0 {
		t.Errorf("a link that resolves is not repaired: %v", repaired)
	}
	if now := fileAt(t, f.root, "Heat.md"); now != heat {
		t.Errorf("the note that pointed at it was rewritten:\n%s", now)
	}
}

// TestRenamingOntoATakenNameSaysWhatTheNoteIsCalled, and where it still is.
func TestRenamingOntoATakenNameReturnsWhatTheNoteIsCalled(t *testing.T) {
	f := openWindow(t, nil, map[string]string{
		"Old.md":     "# Old\n",
		"Entropy.md": "# Entropy\n",
	})

	answer, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
		Path: "Old.md", Title: "Entropy",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Errorf("a name already taken was answered with %v", code)
	}
	if path := answer.Msg.GetPath(); path != "Old.md" {
		t.Errorf("the note is filed at %q", path)
	}
	if delta := answer.Msg.GetNameSource(); delta != v1.NameSource_NAME_SOURCE_FILENAME {
		t.Errorf("the filename names the note and the answer says %v", delta)
	}
	if now := fileAt(t, f.root, "Entropy.md"); now != "# Entropy\n" {
		t.Errorf("the note already there was written:\n%s", now)
	}
}

// TestRenameNote_RejectsTitleWithoutFilename. The note is not opened for a
// title that leaves nothing to name it. The titles that exercise the rule are
// the core's, in TestRename_RejectsInvalidTitle.
func TestRenameNote_RejectsTitleWithoutFilename(t *testing.T) {
	const target = "# Old\n"
	f := openWindow(t, nil, map[string]string{"Old.md": target})

	answer, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
		Path: "Old.md", Title: "   ",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_INVALID_NAME {
		t.Errorf("a title with no filename in it was answered with %v", code)
	}
	if now := fileAt(t, f.root, "Old.md"); now != target {
		t.Errorf("the rejected rename wrote to the note:\n%s", now)
	}
}

// TestRenamingSaysWhatItCouldNotName. Each rename failure is reported with its
// specific error.
func TestRenamingReturnsWhatItCouldNotName(t *testing.T) {
	for name, c := range map[string]struct {
		path string
		want v1.ErrorCode
	}{
		"a note that is not there": {
			path: "Missing.md",
			want: v1.ErrorCode_ERROR_CODE_NOT_FOUND,
		},
		"a file the vault does not hold as a note": {
			path: "Reading.txt",
			want: v1.ErrorCode_ERROR_CODE_NOT_A_NOTE,
		},
		"a note whose frontmatter cannot be read": {
			path: "Broken.md",
			want: v1.ErrorCode_ERROR_CODE_UNREADABLE,
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := openWindow(t, nil, map[string]string{
				"Reading.txt": "a list\n",
				"Broken.md":   "---\nid: [unterminated\n---\n# Broken\n",
			})

			answer, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
				Path: c.path, Title: "Entropy",
			}))
			if err != nil {
				t.Fatal(err)
			}
			if code := answer.Msg.GetError(); code != c.want {
				t.Errorf("want %v, got %v", c.want, code)
			}
			if !isGone(t, f.root, "Entropy.md") {
				t.Error("a rejected rename left a file under the name it was given")
			}
		})
	}
}

// TestRemoveFile_TrashesAndReturnsDanglingLinks. A removed note or folder goes
// to the trash with everything under it. A link is not wrong because the note
// it names is gone, so it is reported and not repaired.
func TestRemoveFile_TrashesAndReturnsDanglingLinks(t *testing.T) {
	const pointing = "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n\n# Heat\n"
	cases := []struct {
		name, note, removed, trashed string
	}{
		{name: "note", note: "Entropy.md", removed: "Entropy.md", trashed: ".trash/Entropy.md"},
		{name: "folder", note: "physics/Entropy.md", removed: "physics", trashed: ".trash/physics"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := openWindow(t, nil, map[string]string{
				c.note:    "# Entropy\n",
				"Heat.md": pointing,
			})
			waitForScan(t, f)

			answer, err := f.client.RemoveFile(t.Context(), connect.NewRequest(&v1.RemoveFileRequest{
				Path: c.removed,
			}))
			if err != nil {
				t.Fatal(err)
			}
			if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
				t.Fatalf("the %s failed: %v", c.name, code)
			}
			if trashed := answer.Msg.GetTrashPath(); trashed != c.trashed {
				t.Errorf("the %s is at %q", c.name, trashed)
			}
			dangling := answer.Msg.GetDanglingNotes()
			if len(dangling) != 1 || dangling[0] != "Heat.md" {
				t.Errorf("what now reaches nothing came back as %v", dangling)
			}
			if !isGone(t, f.root, c.note) {
				t.Errorf("the %s is still where it was", c.name)
			}
			if now := fileAt(t, f.root, ".trash/"+c.note); now != "# Entropy\n" {
				t.Errorf("the note in the trash holds:\n%s", now)
			}
			if now := fileAt(t, f.root, "Heat.md"); now != pointing {
				t.Errorf("the note whose link reaches nothing was written:\n%s", now)
			}
		})
	}
}

// TestEmptyTrash_DeletesTrashContent. The content is deleted and the
// trash folder stays for the next removal.
func TestEmptyTrash_DeletesTrashContent(t *testing.T) {
	f := openWindow(t, nil, map[string]string{
		"Entropy.md":        "# Entropy\n",
		"physics/Heat.md":   "# Heat\n",
		"physics/Energy.md": "# Energy\n",
	})
	waitForScan(t, f)
	for _, path := range []string{"Entropy.md", "physics"} {
		if _, err := f.client.RemoveFile(t.Context(), connect.NewRequest(&v1.RemoveFileRequest{Path: path})); err != nil {
			t.Fatal(err)
		}
	}

	answer, err := f.client.EmptyTrash(t.Context(), connect.NewRequest(&v1.EmptyTrashRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if undeleted := answer.Msg.GetFailedPaths(); len(undeleted) != 0 {
		t.Errorf("undeleted: %v", undeleted)
	}
	for _, path := range []string{".trash/Entropy.md", ".trash/physics/Heat.md", ".trash/physics"} {
		if !isGone(t, f.root, path) {
			t.Errorf("%s is still on the disk", path)
		}
	}
	if _, err := os.Stat(filepath.Join(f.root, ".trash")); err != nil {
		t.Errorf("the trash folder is gone: %v", err)
	}
}

// TestRemovingARemadeNote. A note removed, made again under the same name, and
// removed a second time is put into the trash with a suffix.
func TestRemovingARemadeNote(t *testing.T) {
	f := openWindow(t, nil, map[string]string{"Entropy.md": "# Entropy\n"})

	answer1, err := f.client.RemoveFile(t.Context(), connect.NewRequest(&v1.RemoveFileRequest{
		Path: "Entropy.md",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer1.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("first removal failed: %v", code)
	}

	created, err := f.client.CreateNote(t.Context(), connect.NewRequest(&v1.CreateNoteRequest{
		Title: "Entropy",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := created.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("create note failed: %v", code)
	}

	answer2, err := f.client.RemoveFile(t.Context(), connect.NewRequest(&v1.RemoveFileRequest{
		Path: "Entropy.md",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer2.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("second removal failed: %v", code)
	}
	if trashed := answer2.Msg.GetTrashPath(); trashed != ".trash/Entropy-2.md" {
		t.Errorf("second removal trashed: %q, want .trash/Entropy-2.md", trashed)
	}
}

// TestWatchVaultChanges_ReportsRemovedAsset. The watcher reports only
// the paths the vault holds a source for, and a picture is not one of them.
func TestWatchVaultChanges_ReportsRemovedAsset(t *testing.T) {
	client, root := openVault(t, map[string]string{
		"Note.md":            "---\ntitle: Note\n---\n\n# Note\n",
		"assets/diagram.png": "a picture, near enough\n",
	})

	changes := openChanges(t, client)

	reported := getReportedPaths(changes)

	answer, err := client.RemoveFile(t.Context(), connect.NewRequest(&v1.RemoveFileRequest{
		Path: "assets/diagram.png",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the file failed: %v", code)
	}
	if !isGone(t, root, "assets/diagram.png") {
		t.Fatal("the file is still where it was")
	}

	select {
	case paths := <-reported:
		if !slices.Contains(paths, "assets/diagram.png") {
			t.Errorf("the removal was reported as %v", paths)
		}
	case <-time.After(5 * time.Second):
		t.Error("the removal reached nobody, and the tree still draws the row")
	}
}

// TestNeitherARenameNorARemoveIsTakenWhileTheWindowIsGoing. The door is shut on
// what would reach the vault after the writes already taken have landed.
func TestNeitherARenameNorARemoveIsTakenWhileTheWindowIsGoing(t *testing.T) {
	f := openWindow(t, nil, map[string]string{"Entropy.md": "# Entropy\n"})
	testsupport.CloseAfter(t, f.installation)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if !f.installation.FlushPending(ctx) {
		t.Fatal("the vault did not settle with nobody holding anything")
	}

	if _, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
		Path: "Entropy.md", Title: "Thermodynamics",
	})); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("a rename after the door was shut was answered with %v", err)
	}
	if _, err := f.client.RemoveFile(t.Context(), connect.NewRequest(&v1.RemoveFileRequest{
		Path: "Entropy.md",
	})); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Errorf("a remove after the door was shut was answered with %v", err)
	}
	if now := fileAt(t, f.root, "Entropy.md"); now != "# Entropy\n" {
		t.Errorf("the note was written after the door was shut:\n%s", now)
	}
}

// TestRenamingSaysWhatANoteCannotBeCalled. A title the vault cannot show the
// note under fails, and a title the `title` key can carry is written there
// whatever the note held before.
func TestRenamingReturnsWhatANoteCannotBeCalled(t *testing.T) {
	for name, c := range map[string]struct {
		activeItem string
		title      string
		want       v1.ErrorCode
		file       string
	}{
		"a note carrying a heading takes the key, the heading naming nothing": {
			activeItem: "# Old\n",
			title:      "C#",
			file:       "---\ntitle: C#\n",
		},
		"a filename that cannot carry it hands the title to the key": {
			activeItem: "A measure.\n",
			title:      "C#",
			file:       "---\ntitle: C#\n",
		},
		"a title over more than one line": {
			activeItem: "---\ntitle: Old\n---\nbody\n",
			title:      "one\ntwo",
			want:       v1.ErrorCode_ERROR_CODE_INVALID_NAME,
		},
		"the key carries the hash, so the note is renamed": {
			activeItem: "---\ntitle: Old\n---\nbody\n",
			title:      "C#",
			file:       "---\ntitle: C#\n",
		},
		"a frontmatter written on one line cannot be changed a key at a time": {
			activeItem: "---\n{title: Old, id: 01J8}\n---\n# Old\n",
			title:      "Entropy",
			want:       v1.ErrorCode_ERROR_CODE_UNREADABLE,
		},
		// Nothing closes the block, so nothing in the file is frontmatter and
		// the filename names the note. The file moves and is not written to.
		"a frontmatter block that is never closed": {
			activeItem: "---\ntitle: Old\n# Old\n",
			title:      "Entropy",
			file:       "---\ntitle: Old\n# Old\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := openWindow(t, nil, map[string]string{"Old.md": c.activeItem})

			answer, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
				Path: "Old.md", Title: c.title,
			}))
			if err != nil {
				t.Fatalf("want an answer the window can read, got %v", err)
			}
			if code := answer.Msg.GetError(); code != c.want {
				t.Errorf("want %v, got %v", c.want, code)
			}
			if c.want != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
				if now := fileAt(t, f.root, "Old.md"); now != c.activeItem {
					t.Errorf("the rejected rename wrote to the note:\n%s", now)
				}
				return
			}
			if now := fileAt(t, f.root, answer.Msg.GetPath()); !strings.HasPrefix(now, c.file) {
				t.Errorf("the note holds:\n%s", now)
			}
		})
	}
}

// TestARenamedNoteIsStillLinkedTo. A rename files a note under a name a link
// can be written by, and the repair crosses to the window. The titles that
// exercise the rule are the core's, in
// TestARenamedNoteIsStillReachedByTheLinksThatNameIt.
func TestARenamedNoteIsStillLinkedTo(t *testing.T) {
	f := openWindow(t, nil, map[string]string{
		"Entropy.md": "# Entropy\n",
		"Heat.md":    "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n\n# Heat\n",
	})
	waitForScan(t, f)

	answer, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
		Path: "Entropy.md", Title: "Notes [[draft]]",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the rename failed: %v", code)
	}
	repaired := answer.Msg.GetMoveResult().GetRepairedNotes()
	if len(repaired) != 1 || repaired[0] != "Heat.md" {
		t.Fatalf("want the note whose link broke repaired, got %v", repaired)
	}
	name := strings.TrimSuffix(answer.Msg.GetPath(), ".md")
	if now := fileAt(t, f.root, "Heat.md"); !strings.Contains(now, "to: "+name) &&
		!strings.Contains(now, "to: '"+name+"'") && !strings.Contains(now, `to: "`+name+`"`) {
		t.Errorf("the link does not reach %q:\n%s", name, now)
	}
}

// stuck is an index that will not file a row under the path a file moved to.
type stuck struct{ sourceport.SourceRepository }

func (stuck) MoveSources(context.Context, domain.VaultID, string, string) error {
	return errors.New("the index would not file the row under the new path")
}

func TestAMoveThatCameApartAfterTheFileLandedReturnsWhereItWent(t *testing.T) {
	f := openWindow(t, nil, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n",
	})
	moved := note.NewMove(note.MoveDeps{
		Readers: vaultreader.Readers{}, Writers: newVaultWriters(), Links: f.index.NoteQueries(), Names: f.index.NoteQueries(),
		Sources: stuck{f.index.Sources()}, Now: testsupport.NewClock(), Entropy: testsupport.NewEntropy(),
	})

	moveFile := note.NewMoveFile(moved, f.index.Sources(), editor.PagesOf(f.installation).Writes.AdmitWrite)
	mountFileEdit(t, f.mux, f.installation, numenv1connect.FileServiceMoveFileProcedure, &moveFile, nil)

	answer, err := f.client.MoveFile(t.Context(), connect.NewRequest(&v1.MoveFileRequest{
		From: "Entropy.md",
		To:   "notes/Entropy.md",
	}))
	if err != nil {
		t.Fatalf("file moved to new path but client received error: %v", err)
	}
	if to := answer.Msg.GetMoveResult().GetTo(); to != "notes/Entropy.md" {
		t.Errorf("the file the vault holds at notes/Entropy.md is answered for as %q", to)
	}
	if target := onDisk(t, f.root, "notes/Entropy.md"); target == "" {
		t.Error("the file the client received about holds nothing")
	}
}

func TestRenameNote_ReturnsTitleWhenPostMoveStepFails(t *testing.T) {
	f := openWindow(t, nil, map[string]string{
		"Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n",
	})
	waitForScan(t, f)
	rename := note.NewRename(note.MoveDeps{
		Readers: vaultreader.Readers{}, Writers: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, Now: testsupport.NewClock(), Entropy: testsupport.NewEntropy(),
	}, newNoteMoverFailingToIndex(f.index),
		nil,
	)

	mountNoteEdit(t, f.mux, f.installation, numenv1connect.NoteServiceRenameNoteProcedure, nil, nil, &rename)

	answer, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
		Path:  "Entropy.md",
		Title: "Enthalpy",
	}))
	if err != nil {
		t.Fatalf("the note was written and the client received %v", err)
	}
	if title := answer.Msg.GetTitle(); title != "Enthalpy" {
		t.Errorf("the note is called %q", title)
	}
	if path := answer.Msg.GetPath(); path != "Enthalpy.md" {
		t.Errorf("the note is filed at %q", path)
	}
}
