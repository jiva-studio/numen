package pull

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

const (
	declaredMask = ".numen/demo/*.db"
	declaredPath = ".numen/demo/atlas.db"
)

func newDeclaredWorld(t *testing.T) *pulltest.World {
	t.Helper()
	w := pulltest.NewWorld(t)
	w.Data.Entries = []host.VaultData{{Owner: "demo", ID: "atlas", Mask: declaredMask}}
	w.Data.Kept.Masks = []string{declaredMask}
	return w
}

func addFile(w *pulltest.World, filePath, content string, modified time.Time) {
	w.Files.Stats[filePath] = domain.FileStat{Path: filePath, Size: int64(len(content)), Hash: note.Hash([]byte(content)), ModTime: modified}
}

func pullPage(t *testing.T, w *pulltest.World, revisions ...*note.StoredRevision) {
	t.Helper()
	page := note.RevisionPage{Changes: revisions, NextSeq: revisions[len(revisions)-1].Seq}
	// A pull from the start reads the page for the declared files and again for the notes.
	w.Revisions.Pages = []note.RevisionPage{page, page}
	if _, err := execute(t, w); err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
}

func TestExecute_WritesADeclaredFileAnotherDeviceAdded(t *testing.T) {
	for name, content := range map[string]string{"text": "atlas", "binary": "\x00\x01\x02"} {
		t.Run(name, func(t *testing.T) {
			w := newDeclaredWorld(t)
			stored, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, declaredPath, []byte(content))

			pullPage(t, w, stored)

			if got := string(w.Files.Created[declaredPath]); got != content {
				t.Errorf("Execute() wrote %q, want %q", got, content)
			}
			if len(w.State.Records) != 1 || w.State.Records[0].Path != declaredPath {
				t.Errorf("Execute() records = %+v, want one at %s", w.State.Records, declaredPath)
			}
		})
	}
}

func TestExecute_DownloadsAHeavyDeclaredFileOnADeviceThatDownloadsOnDemand(t *testing.T) {
	w := newDeclaredWorld(t)
	w.LazyHeavy = true
	stored, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, declaredPath, []byte("atlas"))

	pullPage(t, w, stored)

	if len(w.Absent.Put) != 0 || string(w.Files.Created[declaredPath]) != "atlas" {
		t.Errorf("Execute() listed %+v and wrote %q, want the file downloaded", w.Absent.Put, w.Files.Created[declaredPath])
	}
}

func TestExecute_PassesOverAFileNoEntryDeclares(t *testing.T) {
	for name, filePath := range map[string]string{
		"the settings":             ".numen/settings.json",
		"a file of an entry off":   ".numen/other/atlas.db",
		"a file of the sync":       ".numen/numen-sync/files.json",
		"a hidden file of a mask":  ".numen/demo/.atlas.db",
		"a name off the mask":      ".numen/demo/atlas.txt",
		"a folder below the mask":  ".numen/demo/deep/atlas.db",
		"an upper case named file": ".numen/demo/Atlas.db",
	} {
		t.Run(name, func(t *testing.T) {
			w := newDeclaredWorld(t)
			stored, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, filePath, []byte("intruder"))

			pullPage(t, w, stored)

			if len(w.Files.Created)+len(w.Files.Written)+len(w.Transfers.Placed) != 0 {
				t.Errorf("Execute() wrote %v %v %v, want nothing", w.Files.Created, w.Files.Written, w.Transfers.Placed)
			}
			if w.State.Link.ServerSeq != 1 {
				t.Errorf("Execute() ServerSeq = %d, want 1", w.State.Link.ServerSeq)
			}
		})
	}
}

func TestExecute_RemovesADeclaredFileAnotherDeviceRemovedAlsoWhenItChangedHere(t *testing.T) {
	w := newDeclaredWorld(t)
	addFile(w, declaredPath, "changed here", w.Clock.Time)
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: "old", Version: 1}}

	pullPage(t, w, w.MakeRemoval(1, pulltest.MakeFileID(1), 2))

	if len(w.Transfers.Removals) != 1 || w.Transfers.Removals[0].Path != declaredPath {
		t.Errorf("Execute() removals = %+v, want %s", w.Transfers.Removals, declaredPath)
	}
	if len(w.Guard.Inputs) != 0 && len(w.Guard.Inputs[0].Candidates) != 0 {
		t.Errorf("Execute() asked the guard about %+v, want no removal of a declared file", w.Guard.Inputs[0].Candidates)
	}
	if len(w.State.Records) != 0 {
		t.Errorf("Execute() records = %+v, want none", w.State.Records)
	}
}

func TestExecute_KeepsTheFileOfAnEntryThatIsOffWhenItIsRemovedElsewhere(t *testing.T) {
	w := newDeclaredWorld(t)
	const off = ".numen/other/atlas.db"
	addFile(w, off, "kept", w.Clock.Time)
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: off, BaseHash: note.Hash([]byte("kept")), Version: 1}}

	pullPage(t, w, w.MakeRemoval(1, pulltest.MakeFileID(1), 2))

	if len(w.Transfers.Removals) != 0 || len(w.State.Records) != 1 {
		t.Errorf("Execute() removals = %+v, records = %+v, want the file and its record kept", w.Transfers.Removals, w.State.Records)
	}
}

func TestExecute_KeepsTheLaterOfTwoChangesOfADeclaredFileAndMakesNoCopy(t *testing.T) {
	for name, tc := range map[string]struct {
		age  time.Duration
		want string
	}{
		"the change of this device is later": {age: time.Hour, want: ""},
		"the change of the other is later":   {age: -time.Hour, want: "theirs"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDeclaredWorld(t)
			addFile(w, declaredPath, "ours", w.Clock.Time.Add(tc.age))
			w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: "old", Version: 1}}
			stored, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 2, declaredPath, []byte("theirs"))

			pullPage(t, w, stored)

			if got := string(w.Files.Written[declaredPath]); got != tc.want {
				t.Errorf("Execute() wrote %q, want %q", got, tc.want)
			}
			if len(w.Conflicts.Inputs) != 0 {
				t.Errorf("Execute() resolved %+v, want no copy", w.Conflicts.Inputs)
			}
			if len(w.State.Records) != 1 || w.State.Records[0].BaseHash != meta.Hash {
				t.Errorf("Execute() records = %+v, want the record at the revision", w.State.Records)
			}
		})
	}
}

func TestExecute_WithADeclaredFileRemovedHereAndChangedElsewhere(t *testing.T) {
	w := newDeclaredWorld(t)
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: "old", Version: 1}}
	stored, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 2, declaredPath, []byte("theirs"))

	pullPage(t, w, stored)

	if len(w.Files.Created)+len(w.Files.Written) != 0 {
		t.Errorf("Execute() wrote %v %v, want nothing", w.Files.Created, w.Files.Written)
	}
}

func TestExecute_DownloadsTheFilesOfAnEntryThatIsBackAndRemovesTheOnesRemovedMeanwhile(t *testing.T) {
	w := newDeclaredWorld(t)
	w.Data.Kept.Masks, w.State.Link.ServerSeq = nil, 7
	const stale = ".numen/demo/stale.db"
	addFile(w, stale, "stale", w.Clock.Time)
	w.State.Records = []transfer.FileRecord{
		{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: note.Hash([]byte("atlas")), Version: 1},
		{FileID: pulltest.MakeFileID(2), Path: stale, BaseHash: note.Hash([]byte("stale")), Version: 1},
	}
	stored, _ := w.MakeRevision(t, 9, pulltest.MakeFileID(1), 1, declaredPath, []byte("atlas"))
	page := note.RevisionPage{Changes: []*note.StoredRevision{stored}, NextSeq: 9, HeadSeq: 9}
	w.Revisions.Pages = []note.RevisionPage{page, page}

	if _, err := execute(t, w); err != nil {
		t.Fatalf("Execute() err = %v", err)
	}

	if !slices.Equal(w.Revisions.Since, []uint64{0, 0}) {
		t.Errorf("Execute() read from %v, want the whole vault", w.Revisions.Since)
	}
	if got := string(w.Files.Created[declaredPath]); got != "atlas" {
		t.Errorf("Execute() wrote %q, want the file downloaded", got)
	}
	if len(w.Transfers.Removals) != 1 || w.Transfers.Removals[0].Path != stale {
		t.Errorf("Execute() removals = %+v, want %s", w.Transfers.Removals, stale)
	}
	if w.Data.Kept.IsListingNeeded {
		t.Error("Execute() left the listing needed")
	}
}

func TestExecute_WithoutARecordOrAtTheSameTime(t *testing.T) {
	for name, tc := range map[string]struct {
		age      time.Duration
		isSynced bool
	}{
		"no record":     {age: time.Hour, isSynced: false},
		"the same time": {age: 0, isSynced: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDeclaredWorld(t)
			addFile(w, declaredPath, "ours", w.Clock.Time.Add(tc.age))
			if tc.isSynced {
				w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: "old", Version: 1}}
			}
			stored, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 2, declaredPath, []byte("theirs"))

			pullPage(t, w, stored)

			if got := string(w.Files.Written[declaredPath]); got != "theirs" {
				t.Errorf("Execute() wrote %q, want the file of the server", got)
			}
		})
	}
}

func TestExecute_CountsNoDeclaredFileInThePauseOfRemovals(t *testing.T) {
	w := newDeclaredWorld(t)
	addFile(w, "Atlas.md", "atlas", w.Clock.Time)
	w.State.Records = []transfer.FileRecord{
		{FileID: pulltest.MakeFileID(1), Path: "Atlas.md", BaseHash: note.Hash([]byte("atlas")), Version: 1},
		{FileID: pulltest.MakeFileID(2), Path: declaredPath, BaseHash: "old", Version: 1},
	}

	pullPage(t, w, w.MakeRemoval(1, pulltest.MakeFileID(1), 2))

	if len(w.Guard.Inputs) != 1 || w.Guard.Inputs[0].Tracked != 1 {
		t.Errorf("Execute() asked the guard with %+v, want one tracked note", w.Guard.Inputs)
	}
}

func TestExecute_WithADeclaredFileThatFails(t *testing.T) {
	refused := errors.New("the file is locked")
	for name, tc := range map[string]struct {
		isRemoval bool
	}{
		"a change":  {isRemoval: false},
		"a removal": {isRemoval: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDeclaredWorld(t)
			declared, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, declaredPath, []byte("atlas"))
			if tc.isRemoval {
				w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: "old", Version: 1}}
				w.Transfers.RemoveErr = refused
				declared = w.MakeRemoval(1, pulltest.MakeFileID(1), 2)
			} else {
				w.Files.StatErr[declaredPath] = refused
			}
			other, _ := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 1, "Atlas.md", []byte("note"))

			pullPage(t, w, declared, other)

			if got := string(w.Files.Created["Atlas.md"]); got != "note" {
				t.Errorf("Execute() wrote %q, want the note", got)
			}
			if w.State.Link.ServerSeq != 0 {
				t.Errorf("Execute() position = %d, want it before the file that failed", w.State.Link.ServerSeq)
			}
		})
	}
}

func TestExecute_WithDataOfTheVaultThatCannotBeLookedAt(t *testing.T) {
	refused := errors.New("the host failed")
	for name, fail := range map[string]func(w *pulltest.World){
		"not listed": func(w *pulltest.World) { w.Data.ListErr = refused },
		"not activated": func(w *pulltest.World) {
			w.Data.Kept.Masks = nil
			w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: "old", Version: 1}}
			w.Files.StatErr[declaredPath] = refused
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newDeclaredWorld(t)
			fail(w)
			kept := len(w.Data.Kept.Masks)
			other, _ := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 1, "Atlas.md", []byte("note"))

			pullPage(t, w, other)

			if got := string(w.Files.Created["Atlas.md"]); got != "note" {
				t.Errorf("Execute() wrote %q, want the note", got)
			}
			if len(w.Data.Kept.Masks) != kept {
				t.Errorf("Execute() entries = %v, want them as they were", w.Data.Kept.Masks)
			}
		})
	}
}

func TestExecute_WithAnAbsentDeclaredFileThatCannotBeRemoved(t *testing.T) {
	w := newDeclaredWorld(t)
	w.Data.Kept.Masks, w.State.Link.ServerSeq = nil, 7
	addFile(w, declaredPath, "stale", w.Clock.Time)
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: "old", Version: 1}}
	w.Transfers.RemoveErr = errors.New("the file is locked")
	other, _ := w.MakeRevision(t, 9, pulltest.MakeFileID(2), 1, "Atlas.md", []byte("note"))
	w.Revisions.Pages = []note.RevisionPage{{Changes: []*note.StoredRevision{other}, NextSeq: 9, HeadSeq: 9}}

	if _, err := execute(t, w); err != nil {
		t.Fatalf("Execute() err = %v", err)
	}

	if w.State.Link.ServerSeq != 7 || !w.Data.Kept.IsListingNeeded {
		t.Errorf("Execute() position = %d, listing needed %v, want 7 and true", w.State.Link.ServerSeq, w.Data.Kept.IsListingNeeded)
	}
}

func turnOff(w *pulltest.World) {
	w.Data.Switches = map[vaultlink.DataKey]vaultlink.DataSwitch{{Owner: "demo", ID: "atlas"}: {IsOff: true, Offs: 1}}
}

func TestExecute_ReceivesAndRemovesNothingOfAnEntryThatIsTurnedOff(t *testing.T) {
	w := newDeclaredWorld(t)
	turnOff(w)
	addFile(w, declaredPath, "kept", w.Clock.Time)
	w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: note.Hash([]byte("kept")), Version: 1}}
	added, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(2), 1, ".numen/demo/new.db", []byte("theirs"))

	pullPage(t, w, added, w.MakeRemoval(2, pulltest.MakeFileID(1), 2))

	if len(w.Files.Created)+len(w.Files.Written)+len(w.Transfers.Removals) != 0 {
		t.Errorf("Execute() wrote %v %v and removed %+v, want nothing", w.Files.Created, w.Files.Written, w.Transfers.Removals)
	}
	if len(w.State.Records) != 1 {
		t.Errorf("Execute() records = %+v, want the record kept", w.State.Records)
	}
}

func TestExecute_DownloadsAFileDeletedWhileItsEntryWasOff(t *testing.T) {
	for name, isPulledWhileOff := range map[string]bool{"with a pull while off": true, "with no pull while off": false} {
		t.Run(name, func(t *testing.T) {
			w := newDeclaredWorld(t)
			w.State.Records = []transfer.FileRecord{{FileID: pulltest.MakeFileID(1), Path: declaredPath, BaseHash: note.Hash([]byte("atlas")), Version: 1}}
			stored, _ := w.MakeRevision(t, 9, pulltest.MakeFileID(1), 1, declaredPath, []byte("atlas"))
			page := note.RevisionPage{Changes: []*note.StoredRevision{stored}, NextSeq: 9, HeadSeq: 9}
			w.Revisions.Pages = []note.RevisionPage{page, page}
			turnOff(w)
			if isPulledWhileOff {
				if _, err := execute(t, w); err != nil {
					t.Fatalf("Execute() err = %v", err)
				}
			}
			w.Data.Switches = map[vaultlink.DataKey]vaultlink.DataSwitch{{Owner: "demo", ID: "atlas"}: {IsOff: false, Offs: 1}}

			if _, err := execute(t, w); err != nil {
				t.Fatalf("Execute() err = %v", err)
			}

			if got := string(w.Files.Created[declaredPath]); got != "atlas" || len(w.Transfers.Removals) != 0 {
				t.Errorf("Execute() wrote %q and removed %+v, want the file downloaded", got, w.Transfers.Removals)
			}
		})
	}
}

func TestExecute_WritesTheDeclaredFilesOfTheWholeVaultBeforeItsNotes(t *testing.T) {
	w := newDeclaredWorld(t)
	noteRevision, _ := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "atlas.md", []byte("note"))
	declared, _ := w.MakeRevision(t, 2, pulltest.MakeFileID(2), 1, declaredPath, []byte("atlas"))
	first := note.RevisionPage{Changes: []*note.StoredRevision{noteRevision}, NextSeq: 1, HasMore: true, HeadSeq: 2}
	last := note.RevisionPage{Changes: []*note.StoredRevision{declared}, NextSeq: 2, HeadSeq: 2}
	w.Revisions.Pages = []note.RevisionPage{first, last}
	lost := errors.New("the connection is lost")
	w.Revisions.Errs = map[int]error{2: lost}

	_, err := execute(t, w)

	if !errors.Is(err, lost) {
		t.Fatalf("Execute() err = %v, want %v", err, lost)
	}
	if got := string(w.Files.Created[declaredPath]); got != "atlas" {
		t.Errorf("Execute() wrote %q before the first note, want the declared file", got)
	}
}
