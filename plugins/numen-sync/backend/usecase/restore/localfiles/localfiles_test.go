package localfiles_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/restore/localfiles"
)

// stubFile is a host whose vaults have one file, with the errors of its stat and of its read.
type stubFile struct {
	ports.Host
	ports.Files
	stat    domain.FileStat
	statErr error
	readErr error
	reads   int
}

func (s *stubFile) GetFiles(domain.VaultID) ports.Files { return s }

func (s *stubFile) StatFile(context.Context, string) (domain.FileStat, error) {
	return s.stat, s.statErr
}

func (s *stubFile) Read(context.Context, string) ([]byte, domain.FileStat, error) {
	s.reads++
	return []byte("water"), s.stat, s.readErr
}

func TestReadFile_ReadsTheContentOfASmallFileOnly(t *testing.T) {
	t.Parallel()
	modifiedAt := time.Date(2026, time.November, 25, 10, 30, 0, 0, time.UTC)
	action := restore.Action{FileID: []byte("file"), Path: "Soup.md", ParentRev: []byte("revision"), ParentVersion: 3}
	for _, tc := range []struct {
		name    string
		size    int64
		isSmall bool
	}{
		{"a file of the limit", note.SmallFileLimit, true},
		{"a larger file", note.SmallFileLimit + 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			vault := &stubFile{stat: domain.FileStat{Size: tc.size, ModTime: modifiedAt}}

			file, isThere, err := localfiles.NewReader(vault).ReadFile(t.Context(), "Recipes", action)

			if err != nil || !isThere {
				t.Fatalf("ReadFile = (%t, %v), want the file", isThere, err)
			}
			if string(file.FileID) != "file" || file.Path != "Soup.md" || string(file.ParentRev) != "revision" || file.ParentVersion != 3 || file.ModifiedAt != modifiedAt.UnixNano() {
				t.Errorf("file = %+v, want the file of the action", file)
			}
			if tc.isSmall && (string(file.Content) != "water" || file.Stat != nil) {
				t.Errorf("content = %q with the stat %+v, want the content only", file.Content, file.Stat)
			}
			if !tc.isSmall && (vault.reads != 0 || file.Content != nil || file.Stat == nil || file.Stat.Size != tc.size) {
				t.Errorf("%d reads, content %q and stat %+v, want the stat only", vault.reads, file.Content, file.Stat)
			}
		})
	}
}

func TestReadFile_SkipsAFileThatIsNotThereAndReturnsAnotherError(t *testing.T) {
	t.Parallel()
	failed := errors.New("the disk failed")
	for _, tc := range []struct {
		name             string
		statErr, readErr error
		want             error
	}{
		{"removed", host.ErrNotExist, nil, nil},
		{"a folder", host.ErrNotANote, nil, nil},
		{"not downloaded", host.ErrFileAbsent, nil, nil},
		{"removed before the read", nil, host.ErrNotExist, nil},
		{"evicted before the read", nil, host.ErrFileAbsent, nil},
		{"a failed stat", failed, nil, failed},
		{"a failed read", nil, failed, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			vault := &stubFile{statErr: tc.statErr, readErr: tc.readErr}

			_, isThere, err := localfiles.NewReader(vault).ReadFile(t.Context(), "Recipes", restore.Action{Path: "Soup.md"})

			if isThere || !errors.Is(err, tc.want) {
				t.Errorf("ReadFile = (%t, %v), want no file and %v", isThere, err, tc.want)
			}
		})
	}
}
