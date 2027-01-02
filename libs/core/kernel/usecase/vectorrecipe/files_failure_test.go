package vectorrecipe

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

var errVectorStorage = errors.New("storage failure")

type fileFailures struct {
	Files
	FileStates
	claimErr, releaseErr, listErr, openErr, removeErr, forgetErr error
	claims                                                       int
	removed, forgotten                                           []string
}

func (f *fileFailures) Claim(context.Context, domain.Vault, string) (func() error, error) {
	f.claims++
	return func() error { return f.releaseErr }, f.claimErr
}

func (f *fileFailures) List(context.Context, domain.Vault, string) ([]domain.FileStat, error) {
	return []domain.FileStat{{Path: "embeddings/atlas.db", Size: 1}, {Path: "embeddings/notes.txt"}}, f.listErr
}

func (f *fileFailures) ListFiles(context.Context, domain.VaultID) ([]vector.FileState, error) {
	return []vector.FileState{{Name: "embeddings/atlas.db", Recipe: "atlas", IsOwn: true, IsCurrent: true}}, nil
}

func (f *fileFailures) Open(context.Context, domain.Vault, string) (io.ReadSeekCloser, error) {
	return nil, f.openErr
}

func (f *fileFailures) Remove(_ context.Context, _ domain.Vault, name string) error {
	f.removed = append(f.removed, name)
	return f.removeErr
}

func (f *fileFailures) ForgetFile(_ context.Context, _ domain.VaultID, name string) error {
	f.forgotten = append(f.forgotten, name)
	return f.forgetErr
}

func (f *fileFailures) ListUnwritten(context.Context, domain.VaultID, vector.Recipe, int) ([]vector.SharedVector, error) {
	return []vector.SharedVector{{Hash: []byte("hash")}}, nil
}

func (f *fileFailures) ListUsedHashes(context.Context, domain.VaultID, string) ([][]byte, int, error) {
	return nil, 1, nil
}

func TestFileOperationsHandleStorageFailures(t *testing.T) {
	for name, f := range map[string]*fileFailures{
		"busy":          {claimErr: vault.ErrClaimed},
		"missing vault": {claimErr: edit.ErrNotExist},
		"claim failure": {claimErr: errVectorStorage},
		"open failure":  {openErr: errVectorStorage},
	} {
		t.Run(name, func(t *testing.T) {
			lock := NewFilesLock(f)
			recipe := func() (vector.Recipe, bool) { return vector.Recipe{Key: "atlas", Width: 4}, true }
			read := NewReadFiles(ReadFilesDeps{Lock: lock, Files: f, States: f, Recipe: recipe})
			write := NewWriteFiles(WriteFilesDeps{Lock: lock, Files: f, States: f, Vectors: f, Recipe: recipe})
			clean := NewCleanFiles(CleanFilesDeps{Lock: lock, Files: f, States: f, Used: f, Recipe: recipe})
			v := domain.Vault{ID: "work"}
			skipped, readErr := read.Execute(t.Context(), v)
			if len(skipped) != 0 {
				t.Errorf("skipped = %v, want none", skipped)
			}
			var want error
			if errors.Is(f.claimErr, errVectorStorage) || f.openErr != nil {
				want = errVectorStorage
			}
			for operation, err := range map[string]error{
				"read": readErr, "write": write.Execute(t.Context(), v), "clean": clean.Execute(t.Context(), v),
			} {
				if !errors.Is(err, want) {
					t.Errorf("%s = %v, want %v", operation, err, want)
				}
			}
			if f.claims != 3 {
				t.Errorf("claims = %d, want three", f.claims)
			}
		})
	}
}

func TestFilesLockReportsBothOperationAndReleaseErrors(t *testing.T) {
	f := &fileFailures{releaseErr: errVectorStorage}
	err := NewFilesLock(f).RunLocked(t.Context(), domain.Vault{}, func() error { return edit.ErrNotExist })
	if !errors.Is(err, edit.ErrNotExist) || !errors.Is(err, errVectorStorage) {
		t.Errorf("RunLocked = %v, want both errors", err)
	}
}

func TestRemoveDataHandlesMissingAndFailedFiles(t *testing.T) {
	for name, c := range map[string]struct {
		files                  *fileFailures
		wantErr                error
		wantRemove, wantForget bool
	}{
		"missing folder": {files: &fileFailures{listErr: edit.ErrNotExist}},
		"missing file":   {files: &fileFailures{removeErr: edit.ErrNotExist}, wantRemove: true, wantForget: true},
		"list failure":   {files: &fileFailures{listErr: errVectorStorage}, wantErr: errVectorStorage},
		"remove failure": {files: &fileFailures{removeErr: errVectorStorage}, wantErr: errVectorStorage, wantRemove: true},
		"forget failure": {files: &fileFailures{forgetErr: errVectorStorage}, wantErr: errVectorStorage, wantRemove: true, wantForget: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := c.files
			var reports []domain.VaultID
			remove := NewDeleteVaultFiles(NewFilesLock(f), f, f, func(id domain.VaultID) { reports = append(reports, id) })
			err := remove.RemoveData(t.Context(), domain.Vault{ID: "work"})
			if !errors.Is(err, c.wantErr) || c.wantErr != nil && len(reports) != 0 ||
				c.wantErr == nil && !slices.Equal(reports, []domain.VaultID{"work"}) {
				t.Errorf("RemoveData = %v, reports = %v", err, reports)
			}
			var wantRemoved, wantForgotten []string
			if c.wantRemove {
				wantRemoved = []string{"embeddings/atlas.db"}
			}
			if c.wantForget {
				wantForgotten = []string{"embeddings/atlas.db"}
			}
			if !slices.Equal(f.removed, wantRemoved) || !slices.Equal(f.forgotten, wantForgotten) {
				t.Errorf("removed = %v, forgotten = %v", f.removed, f.forgotten)
			}
		})
	}
}

type closingFile struct{ *bytes.Reader }

func (closingFile) Close() error { return errVectorStorage }

type closeFailure struct{ Files }

func (closeFailure) Open(context.Context, domain.Vault, string) (io.ReadSeekCloser, error) {
	return closingFile{bytes.NewReader([]byte("data"))}, nil
}

func TestReadFileReturnsCloseErrors(t *testing.T) {
	if _, err := readFile(t.Context(), closeFailure{}, domain.Vault{}, "embeddings/atlas.db"); !errors.Is(err, errVectorStorage) {
		t.Errorf("readFile = %v, want close error", err)
	}
}
