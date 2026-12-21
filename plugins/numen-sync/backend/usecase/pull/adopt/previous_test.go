package adopt_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

// moved is a note this device holds under the name it had before the server moved it, with the record of its last
// sync there and the record of the move.
type moved struct {
	w        *pulltest.World
	previous transfer.FileRecord
	next     transfer.FileRecord
	stat     domain.FileStat
}

func newMoveFixture(t *testing.T, from, to string) *moved {
	t.Helper()
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	m := &moved{
		w:        w,
		previous: transfer.FileRecord{FileID: fileID, Path: from, BaseHash: "draft", BlobID: []byte{1}},
		next:     transfer.FileRecord{FileID: fileID, Path: to, BaseHash: "final", BlobID: []byte{2}},
		stat:     domain.FileStat{Path: from, Size: 5, ModTime: w.Clock.Time, Hash: "draft"},
	}
	w.Files.Stats[from] = m.stat
	return m
}

func (m *moved) setRecords(others ...transfer.FileRecord) {
	m.w.SetRecords(append([]transfer.FileRecord{m.previous}, others...)...)
}

func (m *moved) setRecord(t *testing.T) error {
	t.Helper()
	return m.w.NewAdopter().SetRecord(t.Context(), m.next, m.previous, true)
}

func (m *moved) getPath(t *testing.T) string {
	t.Helper()
	record, isFound := m.w.Records.Get(m.next.FileID)
	if !isFound {
		t.Fatal("no record of the moved note")
	}
	return record.Path
}

func (m *moved) listRemovals() []string {
	var paths []string
	for _, removal := range m.w.Transfers.Removals {
		paths = append(paths, removal.Path)
	}
	return paths
}

func other(id byte, filePath string) transfer.FileRecord {
	return transfer.FileRecord{FileID: pulltest.MakeFileID(id), Path: filePath, BaseHash: "other"}
}

func TestAdopt_ReturnsTheErrorOfTheSeal(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	rev, meta := w.MakeRevision(t, 1, fileID, 1, "Plan.md", []byte("plan"))
	locked := errors.New("the keychain is locked")
	w.Crypto.SealErr = locked

	if err := w.NewAdopter().Adopt(t.Context(), rev, meta, transfer.FileRecord{}, false); !errors.Is(err, locked) {
		t.Fatalf("Adopt err = %v, want %v", err, locked)
	}
	if _, isFound := w.Records.Get(fileID); isFound {
		t.Error("a record is set after the seal failed")
	}
}

func TestMakeRecord_SealsTheKeyAgainUnlessTheKnownRecordHasIt(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	rev, meta := w.MakeRevision(t, 1, fileID, 2, "Plan.md", []byte("plan"))
	tests := []struct {
		name      string
		sealedKey []byte
		isKnown   bool
		isSealed  bool
	}{
		{name: "a record not known", sealedKey: []byte("kept key"), isKnown: false, isSealed: true},
		{name: "a known record without a key", sealedKey: nil, isKnown: true, isSealed: true},
		{name: "a known record with a key of one byte", sealedKey: []byte{7}, isKnown: true, isSealed: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := w.Crypto.SealCalls
			previous := transfer.FileRecord{FileID: fileID, BlobID: rev.Revision.BlobID, SealedKey: tt.sealedKey}

			record, err := w.NewAdopter().MakeRecord(t.Context(), rev, meta, previous, tt.isKnown)

			if err != nil {
				t.Fatal(err)
			}
			if isSealed := w.Crypto.SealCalls > before; isSealed != tt.isSealed {
				t.Errorf("sealed = %v, want %v (key %q)", isSealed, tt.isSealed, record.SealedKey)
			}
		})
	}
}

func TestMakeRecord_WrapsTheErrorOfTheSeal(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Plan.md", []byte("plan"))
	locked := errors.New("the keychain is locked")
	w.Crypto.SealErr = locked

	if _, err := w.NewAdopter().MakeRecord(t.Context(), rev, meta, transfer.FileRecord{}, false); !errors.Is(err, locked) {
		t.Errorf("MakeRecord err = %v, want %v wrapped", err, locked)
	}
}

func TestSetRecord_RemovesThePreviousFileOnlyWhenTheNoteMovedAndChanged(t *testing.T) {
	tests := []struct {
		name      string
		isKnown   bool
		to        string
		baseHash  string
		blobID    []byte
		isRemoved bool
	}{
		{name: "a record not known", isKnown: false, to: "Final.md", baseHash: "final", blobID: []byte{2}},
		{name: "a note changed in place", isKnown: true, to: "Draft.md", baseHash: "final", blobID: []byte{2}},
		{name: "a note moved and not changed", isKnown: true, to: "Final.md", baseHash: "draft", blobID: []byte{1}},
		{name: "a note moved with another text", isKnown: true, to: "Final.md", baseHash: "final", blobID: []byte{1}, isRemoved: true},
		{name: "a note moved with another blob", isKnown: true, to: "Final.md", baseHash: "draft", blobID: []byte{2}, isRemoved: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMoveFixture(t, "Draft.md", tt.to)
			m.next.BaseHash, m.next.BlobID = tt.baseHash, tt.blobID
			m.setRecords()

			if err := m.w.NewAdopter().SetRecord(t.Context(), m.next, m.previous, tt.isKnown); err != nil {
				t.Fatal(err)
			}
			if isRemoved := len(m.listRemovals()) > 0; isRemoved != tt.isRemoved || len(m.w.Transfers.Moves) != 0 {
				t.Errorf("removed = %v, moves = %+v, want removed %v and no move", m.listRemovals(), m.w.Transfers.Moves, tt.isRemoved)
			}
		})
	}
}

func TestSetRecord_KeepsThePreviousPathThatIsNotANote(t *testing.T) {
	m := newMoveFixture(t, "Draft.md", "Final.md")
	m.w.Files.StatErr["Draft.md"] = host.ErrNotANote

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if path := m.getPath(t); path != "Final.md" || len(m.listRemovals()) != 0 {
		t.Errorf("record at %q, removed %v, want Final.md and nothing removed", path, m.listRemovals())
	}
}

func TestSetRecord_ReturnsTheReadErrorOfThePreviousFile(t *testing.T) {
	m := newMoveFixture(t, "Draft.md", "Final.md")
	denied := errors.New("permission denied")
	m.w.Files.StatErr["Draft.md"] = denied

	if err := m.setRecord(t); !errors.Is(err, denied) {
		t.Errorf("SetRecord err = %v, want %v", err, denied)
	}
}

func TestSetRecord_KeepsAPreviousFileListedWithoutItsContent(t *testing.T) {
	m := newMoveFixture(t, "Draft.md", "Final.md")
	m.w.Files.StatErr["Draft.md"] = host.ErrFileAbsent
	m.w.Absent.Listed = []host.AbsentFile{{Path: "Draft.md", Size: 5, ModTime: m.stat.ModTime, Hash: "draft"}}

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if len(m.listRemovals()) != 0 {
		t.Errorf("removed = %v, want nothing", m.listRemovals())
	}
	if got := m.getPath(t); got != "Final.md" {
		t.Errorf("path = %q, want Final.md", got)
	}
}

func TestSetRecord_MovesNoAliasThatIsMissing(t *testing.T) {
	m := newMoveFixture(t, "Dir/Note.md", "Dir/note.md")
	delete(m.w.Files.Stats, "Dir/Note.md")
	m.w.Files.Stats["Dir/note.md"] = domain.FileStat{Path: "Dir/note.md", Hash: "final"}

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if len(m.w.Transfers.Moves) != 0 {
		t.Errorf("moves = %+v, want none", m.w.Transfers.Moves)
	}
}

func TestSetRecord_KeepsTheNewPathOfAPreviousFileChangedHere(t *testing.T) {
	m := newMoveFixture(t, "Draft.md", "Final.md")
	m.w.Files.Stats["Draft.md"] = domain.FileStat{Path: "Draft.md", Hash: "edited here"}

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if path := m.getPath(t); path != "Final.md" {
		t.Errorf("record at %q, want Final.md", path)
	}
}

func TestSetRecord_ChecksOnlyRecordsOfTheSameName(t *testing.T) {
	m := newMoveFixture(t, "Draft.md", "Final.md")
	m.setRecords(other(2, "List.md"))
	m.w.Files.Stats["List.md"] = domain.FileStat{Path: "List.md", Size: m.stat.Size, ModTime: m.stat.ModTime, Hash: "draft"}

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if got := m.listRemovals(); len(got) != 1 || got[0] != "Draft.md" {
		t.Errorf("removed = %v, want [Draft.md]", got)
	}
}

func TestSetRecord_RemovesThePreviousFileWhenAnotherRecordOfItsNameHasAnotherFile(t *testing.T) {
	tests := []struct {
		name string
		stat domain.FileStat
		err  error
	}{
		{name: "another text", stat: domain.FileStat{Path: "DRAFT.md", Size: 5, ModTime: time.Date(2026, time.February, 10, 12, 0, 0, 0, time.UTC), Hash: "other"}},
		{name: "another size", stat: domain.FileStat{Path: "DRAFT.md", Size: 6, ModTime: time.Date(2026, time.February, 10, 12, 0, 0, 0, time.UTC), Hash: "draft"}},
		{name: "another time", stat: domain.FileStat{Path: "DRAFT.md", Size: 5, ModTime: time.Date(2026, time.February, 10, 13, 0, 0, 0, time.UTC), Hash: "draft"}},
		{name: "not a note", err: host.ErrNotANote},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMoveFixture(t, "Draft.md", "Final.md")
			m.setRecords(other(2, "DRAFT.md"))
			if tt.err != nil {
				m.w.Files.StatErr["DRAFT.md"] = tt.err
			} else {
				m.w.Files.Stats["DRAFT.md"] = tt.stat
			}

			if err := m.setRecord(t); err != nil {
				t.Fatal(err)
			}
			if got := m.listRemovals(); len(got) != 1 || got[0] != "Draft.md" {
				t.Errorf("removed = %v, want [Draft.md]", got)
			}
		})
	}
}

func TestSetRecord_RemovesThePreviousFileWhenAnotherRecordOfItsNameIsListedWithoutItsContent(t *testing.T) {
	m := newMoveFixture(t, "Draft.md", "Final.md")
	m.setRecords(other(2, "DRAFT.md"))
	m.w.Files.Stats["Draft.md"] = domain.FileStat{Path: "Draft.md", Hash: "draft"}
	m.w.Files.StatErr["DRAFT.md"] = host.ErrFileAbsent
	m.w.Absent.Listed = []host.AbsentFile{{Path: "DRAFT.md", Hash: "draft"}}

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if got := m.listRemovals(); len(got) != 1 || got[0] != "Draft.md" {
		t.Errorf("removed = %v, want [Draft.md]", got)
	}
}

func TestSetRecord_KeepsThePreviousFileWhenALaterRecordOfItsNameHasIt(t *testing.T) {
	m := newMoveFixture(t, "Draft.md", "Final.md")
	m.setRecords(other(2, "DRAFT.md"), other(3, "draft.md"))
	m.w.Files.Stats["DRAFT.md"] = domain.FileStat{Path: "DRAFT.md", Size: 5, ModTime: m.stat.ModTime, Hash: "other"}
	m.w.Files.Stats["draft.md"] = domain.FileStat{Path: "draft.md", Size: 5, ModTime: m.stat.ModTime, Hash: "draft"}

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if got := m.listRemovals(); len(got) != 0 {
		t.Errorf("removed = %v, want nothing", got)
	}
}

func TestSetRecord_ReturnsTheReadErrorOfAnotherRecordOfTheName(t *testing.T) {
	m := newMoveFixture(t, "Draft.md", "Final.md")
	m.setRecords(other(2, "DRAFT.md"))
	denied := errors.New("permission denied")
	m.w.Files.StatErr["DRAFT.md"] = denied

	if err := m.setRecord(t); !errors.Is(err, denied) {
		t.Fatalf("SetRecord err = %v, want %v", err, denied)
	}
	if got := m.listRemovals(); len(got) != 0 {
		t.Errorf("removed = %v, want nothing", got)
	}
}

func TestSetRecord_KeepsACaseAliasWhenAnotherRecordHasTheNewName(t *testing.T) {
	m := newMoveFixture(t, "Dir/Note.md", "Dir/note.md")
	m.setRecords(other(2, "Dir/note.md"))
	m.w.Files.Stats["Dir/note.md"] = domain.FileStat{Path: "Dir/note.md", Size: 9, ModTime: m.stat.ModTime, Hash: "other"}

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if len(m.w.Transfers.Moves) != 0 || len(m.listRemovals()) != 0 {
		t.Errorf("moves = %+v, removed = %v, want none", m.w.Transfers.Moves, m.listRemovals())
	}
}

func TestSetRecord_MovesACaseAliasPastARecordOfAThirdName(t *testing.T) {
	m := newMoveFixture(t, "Dir/Note.md", "Dir/note.md")
	m.setRecords(other(2, "Dir/NOTE.md"))
	m.w.Files.Stats["Dir/NOTE.md"] = domain.FileStat{Path: "Dir/NOTE.md", Size: 9, ModTime: m.stat.ModTime, Hash: "other"}
	m.w.Files.Stats["Dir/note.md"] = domain.FileStat{Path: "Dir/note.md", Hash: "draft"}

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if len(m.w.Transfers.Moves) != 1 {
		t.Errorf("moves = %+v, want the alias moved", m.w.Transfers.Moves)
	}
}

func TestSetRecord_RemovesACaseAliasWhoseNewNameIsFree(t *testing.T) {
	for _, free := range []error{host.ErrNotExist, host.ErrFileAbsent} {
		t.Run(free.Error(), func(t *testing.T) {
			m := newMoveFixture(t, "Dir/Note.md", "Dir/note.md")
			m.w.Files.StatErr["Dir/note.md"] = free

			if err := m.setRecord(t); err != nil {
				t.Fatal(err)
			}
			if got := m.listRemovals(); len(got) != 1 || got[0] != "Dir/Note.md" || len(m.w.Transfers.Moves) != 0 {
				t.Errorf("removed = %v, moves = %+v, want Dir/Note.md removed", got, m.w.Transfers.Moves)
			}
		})
	}
}

func TestSetRecord_ReturnsTheStatErrorOfTheNewName(t *testing.T) {
	m := newMoveFixture(t, "Dir/Note.md", "Dir/note.md")
	denied := errors.New("permission denied")
	m.w.Files.StatErr["Dir/note.md"] = denied

	if err := m.setRecord(t); !errors.Is(err, denied) {
		t.Fatalf("SetRecord err = %v, want %v", err, denied)
	}
	if len(m.w.Transfers.Moves) != 0 {
		t.Errorf("moves = %+v, want none", m.w.Transfers.Moves)
	}
}

func TestSetRecord_SettlesACaseAliasByTheAnswerOfTheMove(t *testing.T) {
	tests := []struct {
		name    string
		moveErr error
		want    string
		removed int
	}{
		{name: "moved", moveErr: nil, want: "Dir/note.md", removed: 0},
		{name: "already there", moveErr: host.ErrAlreadyExists, want: "dir/note.md", removed: 1},
		{name: "gone", moveErr: host.ErrNotExist, want: "dir/note.md", removed: 1},
		{name: "not a note", moveErr: host.ErrNotANote, want: "dir/note.md", removed: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newMoveFixture(t, "Dir/Note.md", "dir/note.md")
			m.w.Files.Stats["dir/note.md"] = domain.FileStat{Path: "dir/note.md", Hash: "draft"}
			m.w.Transfers.MoveErr = tt.moveErr

			if err := m.setRecord(t); err != nil {
				t.Fatal(err)
			}
			if path := m.getPath(t); path != tt.want || len(m.listRemovals()) != tt.removed {
				t.Errorf("record at %q, removed %v, want %q and %d removed", path, m.listRemovals(), tt.want, tt.removed)
			}
		})
	}
}

func TestSetRecord_KeepsTheNewPathWhenThePreviousFileIsMissing(t *testing.T) {
	m := newMoveFixture(t, "Draft.md", "Final.md")
	delete(m.w.Files.Stats, "Draft.md")

	if err := m.setRecord(t); err != nil {
		t.Fatal(err)
	}
	if got := m.getPath(t); got != "Final.md" || len(m.listRemovals()) != 0 {
		t.Errorf("path = %q, removed = %v, want Final.md and nothing removed", got, m.listRemovals())
	}
}
