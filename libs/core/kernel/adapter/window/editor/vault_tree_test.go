package editor_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/windowlifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func getEntries(t *testing.T, f *going, pos string) []*v1.Entry {
	t.Helper()
	answer, err := f.client.ListFiles(t.Context(), connect.NewRequest(&v1.ListFilesRequest{Path: pos}))
	if err != nil {
		t.Fatal(err)
	}
	return answer.Msg.GetEntries()
}

// GetEntryNames is the entries by name, in the order they arrived.
func GetEntryNames(entries []*v1.Entry) []string {
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		out = append(out, entry.GetName())
	}
	return out
}

func folder(t *testing.T, root, path string) bool {
	t.Helper()
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(path)))
	return err == nil && info.IsDir()
}

// TestListingAFolderAnswersInTheOrderToDrawItIn. Folders come first, then
// files, each group by name with case ignored.
func TestListingAFolderAnswersInTheOrderToDrawItIn(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"Zeta.md":            "# Zeta\n",
		"alpha.md":           "# Alpha\n",
		"Notes.txt":          "a list\n",
		"physics/Heat.md":    "# Heat\n",
		"physics/Entropy.md": "# Entropy\n",
	})
	vaulttest.WriteBook(t, f.root, "library/A Book.epub")

	root := getEntries(t, f, "")
	want := []string{"library", "physics", "alpha.md", "Notes.txt", "Zeta.md"}
	if got := GetEntryNames(root); !slices.Equal(got, want) {
		t.Fatalf("the root is drawn as %v", got)
	}
	target := map[string]*v1.Entry{}
	for _, entry := range root {
		target[entry.GetName()] = entry
	}
	if entry := target["physics"]; !entry.GetIsFolder() || entry.GetPath() != "physics" {
		t.Errorf("the folder came back as %+v", entry)
	}
	if !target["alpha.md"].GetIsNote() {
		t.Error("a note is not held as a note")
	}
	if target["Notes.txt"].GetIsNote() {
		t.Error("a file that is not a note is held as one")
	}

	entries := getEntries(t, f, "physics")
	if got := GetEntryNames(entries); !slices.Equal(got, []string{"Entropy.md", "Heat.md"}) {
		t.Fatalf("the folder is drawn as %v", got)
	}
	if path := entries[0].GetPath(); path != "physics/Entropy.md" {
		t.Errorf("the note under a folder is called %q", path)
	}

	shelf := getEntries(t, f, "library")
	if len(shelf) != 1 || shelf[0].GetIsNote() {
		t.Errorf("the library is drawn as %+v", shelf)
	}
}

// TestAListingLeavesOutWhatTheVaultLeavesAlone. A name beginning with a dot
// belongs to a tool, and the folder this application keeps for itself is its
// own.
func TestAListingPreservesOutWhatTheVaultPreservesAlone(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"Entropy.md":      "# Entropy\n",
		".secret.md":      "# Secret\n",
		".hidden/Kept.md": "# Kept\n",
	})
	if isGone(t, f.root, ".secret.md") || !folder(t, f.root, ".hidden") ||
		!folder(t, f.root, vaultconfig.DefaultServiceDir) {
		t.Fatal("the vault does not hold what the listing has to leave out")
	}

	if got := GetEntryNames(getEntries(t, f, "")); !slices.Equal(got, []string{"Entropy.md"}) {
		t.Errorf("the root is drawn as %v", got)
	}
}

// TestAFolderThatIsNotThereIsNotAnEmptyOne. A listing carries no error code, so
// a missing folder and an empty folder are distinguished by the response itself.
func TestAFolderThatIsNotThereIsNotAnEmptyOne(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{"Entropy.md": "# Entropy\n"})

	_, err := f.client.ListFiles(t.Context(), connect.NewRequest(&v1.ListFilesRequest{Path: "physics"}))
	if code := connect.CodeOf(err); code != connect.CodeNotFound {
		t.Errorf("a folder that is not there was answered with %v", code)
	}
	_, err = f.client.ListFiles(t.Context(),
		connect.NewRequest(&v1.ListFilesRequest{Path: "../elsewhere"}))
	if code := connect.CodeOf(err); code != connect.CodeInvalidArgument {
		t.Errorf("a folder outside the vault was answered with %v", code)
	}
}

// TestEverythingTheVaultHoldsMoves. A file of any kind moves, whether or not
// anything reads it.
func TestEverythingTheVaultContainsMoves(t *testing.T) {
	t.Parallel()
	const picture = "\x89PNG\r\n\x1a\n"
	f := openWindow(t, nil, map[string]string{"Diagram.png": picture})
	vaulttest.WriteBook(t, f.root, "A Book.epub")
	waitForScan(t, f)

	for _, one := range []struct{ from, to string }{
		{from: "A Book.epub", to: "library/A Book.epub"},
		{from: "Diagram.png", to: "pictures/Diagram.png"},
	} {
		answer, err := f.client.MoveFile(t.Context(), connect.NewRequest(&v1.MoveFileRequest{
			From: one.from, To: one.to,
		}))
		if err != nil {
			t.Fatal(err)
		}
		if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
			t.Fatalf("moving %s failed: %v", one.from, code)
		}
		moved := answer.Msg.GetMoveResult()
		if moved.GetFrom() != one.from || moved.GetTo() != one.to {
			t.Errorf("what the file did came back as %+v", moved)
		}
		if !isGone(t, f.root, one.from) {
			t.Errorf("%s is still where it was", one.from)
		}
	}
	if now := fileAt(t, f.root, "pictures/Diagram.png"); now != picture {
		t.Errorf("the picture holds %q", now)
	}
	if len(getEntries(t, f, "library")) != 1 {
		t.Error("the book is not in the folder it was sent to")
	}
}

// TestAFolderOfNotesMovesAndIsStillLinkedTo. A link written by name finds its
// note wherever it is filed, so a folder moves without a link being rewritten.
func TestAFolderOfNotesMovesAndIsStillLinkedTo(t *testing.T) {
	t.Parallel()
	const pointing = "---\nlinks:\n  - to: Entropy\n    role: parent\n---\n\n# Heat\n"
	f := openWindow(t, nil, map[string]string{
		"physics/Entropy.md": "# Entropy\n",
		"Heat.md":            pointing,
	})
	waitForScan(t, f)

	answer, err := f.client.MoveFile(t.Context(), connect.NewRequest(&v1.MoveFileRequest{
		From: "physics", To: "science/physics",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the folder failed: %v", code)
	}
	if repaired := answer.Msg.GetMoveResult().GetRepairedNotes(); len(repaired) != 0 {
		t.Errorf("a link written by name was repaired: %v", repaired)
	}
	if now := fileAt(t, f.root, "Heat.md"); now != pointing {
		t.Errorf("the note that points at the folder was written:\n%s", now)
	}
	if now := fileAt(t, f.root, "science/physics/Entropy.md"); now != "# Entropy\n" {
		t.Errorf("the note under the folder holds:\n%s", now)
	}

	center, err := f.client.ListRelatedNotes(t.Context(), connect.NewRequest(&v1.ListRelatedNotesRequest{
		Paths: []string{"Heat.md"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	related := graphOf(t, center.Msg).GetRelatedNotes()
	if len(related) != 1 {
		t.Fatalf("want the one note the link reaches, got %+v", related)
	}
	if path := related[0].GetNote().GetPath(); path != "science/physics/Entropy.md" {
		t.Errorf("the link reaches %q", path)
	}
}

// TestAMoveOntoATakenNameLeavesBothWhereTheyAre. Two files moving to one path is
// a conflict only the user can resolve.
func TestAMoveOntoATakenNamePreservesBothWhereTheyAre(t *testing.T) {
	t.Parallel()
	const target = "# Entropy in physics\n"
	f := openWindow(t, nil, map[string]string{
		"Entropy.md":         "# Entropy\n",
		"physics/Entropy.md": target,
	})
	waitForScan(t, f)

	answer, err := f.client.MoveFile(t.Context(), connect.NewRequest(&v1.MoveFileRequest{
		From: "Entropy.md", To: "physics/Entropy.md",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Errorf("a name already taken was answered with %v", code)
	}
	if moved := answer.Msg.GetMoveResult(); moved != nil {
		t.Errorf("a rejected move said the file did %+v", moved)
	}
	if now := fileAt(t, f.root, "Entropy.md"); now != "# Entropy\n" {
		t.Errorf("the note that was to move holds:\n%s", now)
	}
	if now := fileAt(t, f.root, "physics/Entropy.md"); now != target {
		t.Errorf("the note already there was written:\n%s", now)
	}
}

// TestAMoveOfAPathWithNothingAtItLeavesNothingBehind, and reports an error: the
// core identifies the path as missing.
func TestAMoveOfAPathWithNothingAtItPreservesNothingPrior(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{"Entropy.md": "# Entropy\n"})

	answer, err := f.client.MoveFile(t.Context(), connect.NewRequest(&v1.MoveFileRequest{
		From: "physics", To: "science",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("a path with nothing at it was answered with %v", code)
	}
	if answer.Msg.GetMoveResult() != nil {
		t.Error("a move that did not happen came back with a file under a different name")
	}
	if folder(t, f.root, "science") {
		t.Error("a move that did not happen left a folder behind")
	}
}

// TestAFolderIsMadeWithTheFoldersAboveIt. An empty folder is a place to file
// notes in, and the window can make one before there is anything to put there.
func TestAFolderIsMadeWithTheFoldersAboveIt(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{"Entropy.md": "# Entropy\n"})

	answer, err := f.client.CreateFolder(t.Context(), connect.NewRequest(&v1.CreateFolderRequest{
		Path: "science/physics",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("the folder failed: %v", code)
	}
	if !folder(t, f.root, "science/physics") {
		t.Fatal("the folder is not on the disk")
	}
	if got := GetEntryNames(getEntries(t, f, "science")); !slices.Equal(got, []string{"physics"}) {
		t.Errorf("the folder above is drawn as %v", got)
	}
	if len(getEntries(t, f, "science/physics")) != 0 {
		t.Error("the folder that was made holds something")
	}

	// Creating it again is idempotent.
	again, err := f.client.CreateFolder(t.Context(), connect.NewRequest(&v1.CreateFolderRequest{
		Path: "science/physics",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := again.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("a folder that is already there was answered with %v", code)
	}
}

// TestAFolderIsNotMadeWhereAFileIsFiled. Nothing is written over the file.
func TestAFolderIsNotMadeWhereAFileIsFiled(t *testing.T) {
	t.Parallel()
	const target = "# Entropy\n"
	f := openWindow(t, nil, map[string]string{"Entropy.md": target})

	answer, err := f.client.CreateFolder(t.Context(), connect.NewRequest(&v1.CreateFolderRequest{
		Path: "Entropy.md",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Errorf("a path a file already holds was answered with %v", code)
	}
	if now := fileAt(t, f.root, "Entropy.md"); now != target {
		t.Errorf("the file was written:\n%s", now)
	}
}

// TestAListingSaysWhichOfFourEachNoteIs. The folder identifies which entries are
// notes and the index identifies each note's type, so a tree renders a typed
// note as its type without opening it.
func TestAListingReturnsWhichOfFourEachNoteIs(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"Entropy.md":  "# Entropy\n",
		"Animal.md":   "---\ntype: form\ncolor: brown\n---\n\n## Layout\n",
		"Animals.md":  "---\ntype: sample\n---\n\n## Llama\n\n[[Animal]]\n",
		"Sanskrit.md": "---\ntype: preset\nminutes_a_day: 20\n---\n\n# Sanskrit\n",
		"Notes.txt":   "a list\n",
	})
	f.read(t)

	target := map[string]*v1.Entry{}
	for _, entry := range getEntries(t, f, "") {
		target[entry.GetName()] = entry
	}

	want := map[string]string{
		"Animals.md":  "sample",
		"Animal.md":   "form",
		"Sanskrit.md": "preset",
		"Entropy.md":  "",
		"Notes.txt":   "",
	}
	for name, one := range want {
		if got := target[name].GetType(); got != one {
			t.Errorf("%s is drawn as %v, want %v", name, got, one)
		}
	}
}

// TestMorePathsThanStandingAnswersAtOnceAreRefused. A path with nothing at it
// is absent from the answer, so an answer cut to fit the ceiling would be one a
// caller cannot tell from a path holding nothing.
func TestMorePathsThanActiveAnswersAtOnceAreRefused(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{"Entropy.md": "# Entropy\n"})
	f.read(t)

	paths := make([]string, 0, 201)
	for i := range 201 {
		paths = append(paths, fmt.Sprintf("Note%03d.md", i))
	}

	_, err := f.client.ListFileKinds(t.Context(), connect.NewRequest(&v1.ListFileKindsRequest{Paths: paths}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("err = %v, want the paths named to be rejected", err)
	}
}

func getKindsByPath(t *testing.T, f *going, paths ...string) map[string]*v1.FileKind {
	t.Helper()
	answer, err := f.client.ListFileKinds(t.Context(),
		connect.NewRequest(&v1.ListFileKindsRequest{Paths: paths}))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]*v1.FileKind{}
	for _, one := range answer.Msg.GetKinds() {
		out[one.GetPath()] = one
	}
	return out
}

// TestAPathSaysWhatStandsThere. A window holding only a path opens it in the
// matching editor, and this query determines which editor that is.
func TestAPathReturnsWhatExistsThere(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{
		"Entropy.md":   "# Entropy\n",
		"Animal.md":    "---\ntype: form\ncolor: brown\n---\n\n## Layout\n",
		"Animals.md":   "---\ntype: sample\n---\n\n## Llama\n\n[[Animal]]\n",
		"Sanskrit.md":  "---\ntype: preset\nminutes_a_day: 20\n---\n\n# Sanskrit\n",
		"Physics.epub": "an epub\n",
		"Scan.pdf":     "a scan\n",
		"Notes.txt":    "a list\n",
	})
	f.read(t)

	target := getKindsByPath(t, f, "Animals.md", "Animal.md", "Sanskrit.md",
		"Entropy.md", "Physics.epub", "Scan.pdf", "Notes.txt", "Gone.md")

	// each in the reader made for it.
	want := map[string]struct {
		isNote bool
		is     string
	}{
		"Animals.md":   {true, "sample"},
		"Animal.md":    {true, "form"},
		"Sanskrit.md":  {true, "preset"},
		"Entropy.md":   {true, ""},
		"Physics.epub": {false, ""},
		"Scan.pdf":     {false, ""},
		"Notes.txt":    {false, ""},
	}
	for path, one := range want {
		status, reply := target[path]
		if !reply {
			t.Errorf("%s was not answered about at all", path)
			continue
		}
		if status.GetIsNote() != one.isNote || status.GetType() != one.is {
			t.Errorf("%s stands as note %v %v, want %v %v", path, status.GetIsNote(), status.GetType(), one.isNote, one.is)
		}
	}

	// A path with nothing at it differs from a file the vault ignores: the query
	// reports on the first and not on the second.
	if _, replyVal := target["Gone.md"]; replyVal {
		t.Error("a path with nothing at it was answered about anyway")
	}
}

// TestABookStandsThereBeforeAnythingHasReadIt. The index holds no note for a
// book and never will, so an answer drawn from it alone leaves every book out
// and a window reads that absence as an ordinary note.
func TestABookExistsThereBeforeAnythingHasReadIt(t *testing.T) {
	t.Parallel()
	f := openWindow(t, nil, map[string]string{"Entropy.md": "# Entropy\n"})

	// Written after the vault opened and was queried, so no read has occurred.
	if err := os.WriteFile(filepath.Join(f.root, "Physics.epub"), []byte("an epub\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	status := getKindsByPath(t, f, "Physics.epub")["Physics.epub"]
	if status == nil || status.GetIsNote() {
		t.Errorf("a book nothing has read stands as %v", status)
	}
}

// TestImports_DroppedFileAppearsInTree covers the drop path: the window passes
// the dropped file to the vault, which stores it, and every window rendering
// the vault is notified of its location.
// The watcher does not report image files, so the stream is the only way the
// tree learns of one.
func TestImports_DroppedFileAppearsInTree(t *testing.T) {
	t.Parallel()
	opened := openVaultWithWindow(t, map[string]string{
		"physics/Entropy.md": "---\ntitle: Entropy\n---\n\n# Entropy\n",
	})
	client, root, installation := opened.client, opened.root, opened.installation

	outside := t.TempDir()
	cover := filepath.Join(outside, "Cover.png")
	if err := os.WriteFile(cover, []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}

	changes := openChanges(t, client)

	reported := getReportedPaths(changes)

	installation.ImportFiles(t.Context(), "physics", []string{cover})

	target, err := os.ReadFile(filepath.Join(root, "physics", "Cover.png"))
	if err != nil {
		t.Fatalf("the file did not arrive: %v", err)
	}
	if string(target) != "PNG" {
		t.Errorf("the file arrived as %q", target)
	}

	select {
	case paths := <-reported:
		if !slices.Equal(paths, []string{"physics/Cover.png"}) {
			t.Errorf("reported %v", paths)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the drop never reached the listener")
	}
}

// A file that already exists is unchanged, and the cause of the failed drop is
// listed among the window's operations.
func TestImports_ExistingNameKeepsFileAndReportsTask(t *testing.T) {
	t.Parallel()
	opened := openVaultWithWindow(t, map[string]string{"Entropy.md": "# Mine\n"})
	rendered, root, installation := opened.window, opened.root, opened.installation

	outside := t.TempDir()
	theirs := filepath.Join(outside, "Entropy.md")
	if err := os.WriteFile(theirs, []byte("# Theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	installation.ImportFiles(t.Context(), "", []string{theirs})

	target, err := os.ReadFile(filepath.Join(root, "Entropy.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(target) != "# Mine\n" {
		t.Errorf("the note that was there is now %q", target)
	}

	answer, err := rendered.WatchTasks(t.Context(), connect.NewRequest(&v1.WatchTasksRequest{WindowId: windowlifecycle.Editor}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, answer)
	if !answer.Receive() {
		t.Fatalf("nothing said what the window is doing: %v", answer.Err())
	}

	var response string
	for _, item := range answer.Msg().GetTasks() {
		if item.GetFailureReason() != "" {
			response = item.GetFailureReason()
		}
	}
	if response == "" {
		t.Fatal("the rejection was never said")
	}
	if !strings.Contains(response, "Entropy.md") {
		t.Errorf("the rejection says %q", response)
	}
}

func TestResolveAddressesRejectsAVaultTheWindowDoesNotShow(t *testing.T) {
	t.Parallel()
	client, _ := openVault(t, map[string]string{"Entropy.md": "heat\n"})

	_, err := client.ResolveAddresses(t.Context(), connect.NewRequest(&v1.ResolveAddressesRequest{
		VaultId: "elsewhere", Text: "[[Entropy]]",
	}))

	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("got %v, want invalid argument", err)
	}
}

func TestRenameTitledNoteOntoTakenNameFailsAndWritesNothing(t *testing.T) {
	t.Parallel()
	const old = "---\ntitle: Old\n---\n\nA measure.\n"
	f := openWindow(t, nil, map[string]string{
		"Old.md":     old,
		"Entropy.md": "# Entropy\n",
	})

	answer, err := f.client.RenameNote(t.Context(), connect.NewRequest(&v1.RenameNoteRequest{
		Path: "Old.md", Title: "Entropy",
	}))
	if err != nil {
		t.Fatal(err)
	}

	if code := answer.Msg.GetError(); code != v1.ErrorCode_ERROR_CODE_ALREADY_EXISTS {
		t.Errorf("a name already taken returned %v", code)
	}
	if path := answer.Msg.GetPath(); path != "Old.md" {
		t.Errorf("the note is filed at %q", path)
	}
	if now := fileAt(t, f.root, "Old.md"); now != old {
		t.Errorf("the note was written although the rename failed:\n%s", now)
	}
	if now := fileAt(t, f.root, "Entropy.md"); now != "# Entropy\n" {
		t.Errorf("the note already there was written:\n%s", now)
	}
}
