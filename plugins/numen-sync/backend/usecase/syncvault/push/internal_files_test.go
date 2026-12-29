package push

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	note0        = "zebra.md"
	internalPath = ".numen/demo/atlas.db"
)

func (f *fixture) addInternalChange() {
	f.addSmallFile(note0, []byte("note"))
	f.addSmallFile(internalPath, []byte("atlas"))
	f.files.Stats[internalPath] = f.transfers.Ranges[internalPath].Stat
	f.scan.Changes = []transfer.Change{{Path: note0, Hash: "hn", Size: 4}}
	f.internal.Changes.Changes = []transfer.Change{{Path: internalPath, Hash: "ha", Size: 5}}
}

func getSentPaths(calls []ports.CommitInput) []string {
	var paths []string
	for _, call := range calls {
		for _, file := range call.Files {
			paths = append(paths, file.Path)
		}
	}
	return paths
}

func TestPush_SendsTheNotesBeforeTheDeclaredFilesAndKeepsTheirFailureApart(t *testing.T) {
	f := newFixture(t)
	f.addInternalChange()
	refused := errors.New("the storage is full")
	f.commit.Answer = func(call int, _ ports.CommitInput) ([]ports.CommitOutcome, error) {
		if call == 1 {
			return nil, nil
		}
		return nil, refused
	}

	result, err := f.use.Execute(t.Context(), ports.PushInput{VaultID: vaultID})

	if err != nil || !errors.Is(result.InternalErr, refused) {
		t.Fatalf("Execute() = %v and InternalErr %v, want nil and %v", err, result.InternalErr, refused)
	}
	got := getSentPaths(f.commit.Calls())
	if len(got) != 2 || got[0] != note0 || got[1] != internalPath {
		t.Errorf("Execute() sent %v, want the note and then the declared file", got)
	}
}

func TestPush_DoesNotSendAChangeOfADeclaredFileOverItsRemoval(t *testing.T) {
	f := newFixture(t)
	f.addInternalChange()
	f.scan.Changes = nil
	f.state.Records = []transfer.FileRecord{{FileID: []byte("file"), Path: internalPath, HeadRev: []byte("rev"), Version: 1}}
	f.commit.Outcomes = []ports.CommitOutcome{getRemovedOutcome([]byte("file"), internalPath)}

	result, err := f.use.Execute(t.Context(), ports.PushInput{VaultID: vaultID})

	if err != nil {
		t.Fatalf("Execute() err = %v", err)
	}
	if calls := len(f.commit.Calls()); calls != 1 || !result.IsRetry {
		t.Errorf("Execute() committed %d times with IsRetry %v, want once and a pull", calls, result.IsRetry)
	}
}

func TestPush_AsksTheGuardAboutNotesOnly(t *testing.T) {
	f := newFixture(t)
	f.state.Records = []transfer.FileRecord{
		{FileID: []byte("note"), Path: note0}, {FileID: []byte("atlas"), Path: internalPath},
	}
	f.internal.Changes.Removals = f.state.Records[1:]

	if _, err := f.use.Execute(t.Context(), ports.PushInput{VaultID: vaultID}); err != nil {
		t.Fatalf("Execute() err = %v", err)
	}

	for _, in := range f.guard.Inputs {
		if in.Tracked != 1 || len(in.Candidates) != 0 {
			t.Errorf("Execute() asked the guard with %+v, want one tracked note and no candidate", in)
		}
	}
	if len(f.remove.Inputs) != 1 || f.remove.Inputs[0].Records[0].Path != internalPath {
		t.Errorf("Execute() removed %+v, want the declared file", f.remove.Inputs)
	}
}

func getRemovedOutcome(fileID []byte, filePath string) ports.CommitOutcome {
	return ports.CommitOutcome{
		FileID: fileID, Path: filePath, Status: transfer.ParentMismatch,
		Head: &note.StoredRevision{ID: []byte("head"), Revision: &note.Revision{IsDeleted: true, FileVersion: 2}},
	}
}

func TestPush_WithDeclaredFilesThatCannotBeLookedAt(t *testing.T) {
	f := newFixture(t)
	f.addInternalChange()
	f.internal.Changes = transfer.InternalChanges{}
	refused := errors.New("the file is locked")
	f.internal.Err = refused

	result, err := f.use.Execute(t.Context(), ports.PushInput{VaultID: vaultID})

	if err != nil || !errors.Is(result.InternalErr, refused) {
		t.Fatalf("Execute() = %v and InternalErr %v, want nil and %v", err, result.InternalErr, refused)
	}
	if got := getSentPaths(f.commit.Calls()); len(got) != 1 || got[0] != note0 {
		t.Errorf("Execute() sent %v, want the note", got)
	}
}

func TestPush_WithASaveDuringTheReadOfADeclaredFile(t *testing.T) {
	read := time.Date(2026, time.January, 10, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		now  time.Time
		want int
	}{
		"written again": {now: read.Add(time.Second), want: 1},
		"as it was":     {now: read, want: 2},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.addInternalChange()
			part := f.transfers.Ranges[internalPath]
			part.Stat.ModTime = read
			f.transfers.Ranges[internalPath] = part
			stat := part.Stat
			stat.ModTime = tc.now
			f.files.Stats[internalPath] = stat

			if _, err := f.use.Execute(t.Context(), ports.PushInput{VaultID: vaultID}); err != nil {
				t.Fatalf("Execute() err = %v", err)
			}

			var sent []transfer.File
			for _, call := range f.commit.Calls() {
				sent = append(sent, call.Files...)
			}
			if len(sent) != tc.want {
				t.Fatalf("Execute() sent %d files, want %d", len(sent), tc.want)
			}
			if tc.want == 2 && sent[1].ModifiedAt != read.UnixNano() {
				t.Errorf("Execute() sent the time %d, want that of the content %d", sent[1].ModifiedAt, read.UnixNano())
			}
		})
	}
}

func TestHasUnsent_WithAChangeOfADeclaredFileOnly(t *testing.T) {
	f := newFixture(t)
	f.addInternalChange()
	f.scan.Changes = nil

	_, isUnsent, err := f.use.HasUnsent(t.Context(), ports.PushInput{VaultID: vaultID})

	if err != nil || !isUnsent {
		t.Errorf("HasUnsent() = %v, %v, want true", isUnsent, err)
	}
}
