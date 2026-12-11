package droporphans_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/droporphans"
)

const guidePath = "Books/Guide.pdf"

func newDrop(w *synctest.PhoneWorld) *droporphans.DropOrphans {
	return droporphans.NewDropOrphans(droporphans.Deps{Host: w.Phone.Host, Records: w.Phone.State, Locker: w.Phone.State})
}

func TestDropOrphans_KeepsTheListedFileThatTheSyncHasARecordOf(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)

	if err := newDrop(w).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !w.Phone.IsAbsent(t, synctest.PhoneVault, guidePath) {
		t.Error("the phone does not list the guide any more although the sync has a record of it")
	}
}

func TestDropOrphans_RemovesTheEntryOfAFileTheSyncHasNoRecordOf(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	if err := w.Phone.State.WriteRecords(t.Context(), synctest.PhoneVault, nil); err != nil {
		t.Fatal(err)
	}

	if err := newDrop(w).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if files := w.Phone.ListAbsent(t, synctest.PhoneVault); len(files) != 0 {
		t.Errorf("the phone lists %+v, want nothing: the sync has no record of the vault", files)
	}
}

func TestDropOrphans_KeepsADownloadedFile(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	content := w.WriteGuide(t, guidePath)
	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Fatal(err)
	}
	if err := w.Phone.State.WriteRecords(t.Context(), synctest.PhoneVault, nil); err != nil {
		t.Fatal(err)
	}

	if err := newDrop(w).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); !ok || got != content {
		t.Error("the file on the device was removed with the entries")
	}
}

type stubAbsent struct {
	ports.Absent
	files []host.AbsentFile
	err   error
}

func (s stubAbsent) ListAbsentFiles(context.Context) ([]host.AbsentFile, error) {
	return s.files, s.err
}

type stubFiles struct {
	ports.Files
	errs map[string]error
}

func (s stubFiles) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	return domain.FileStat{}, s.errs[path]
}

type stubTransfers struct {
	ports.Transfers
	errs    map[string]error
	removed []string
}

func (s *stubTransfers) RemoveFile(_ context.Context, path string, _ *domain.FileStat) (host.RemoveFileResult, error) {
	s.removed = append(s.removed, path)
	return host.RemoveFileResult{}, s.errs[path]
}

type stubHost struct {
	ports.Host
	vaults    []domain.Vault
	vaultsErr error
	absent    map[domain.VaultID]ports.Absent
	files     map[domain.VaultID]ports.Files
	transfers map[domain.VaultID]ports.Transfers
}

func (s stubHost) GetVaults(context.Context) ([]domain.Vault, error) {
	return s.vaults, s.vaultsErr
}
func (s stubHost) GetAbsent(id domain.VaultID) ports.Absent       { return s.absent[id] }
func (s stubHost) GetFiles(id domain.VaultID) ports.Files         { return s.files[id] }
func (s stubHost) GetTransfers(id domain.VaultID) ports.Transfers { return s.transfers[id] }

type stubRecords struct {
	records map[domain.VaultID][]transfer.FileRecord
	errs    map[domain.VaultID]error
}

func (s stubRecords) ReadRecords(_ context.Context, id domain.VaultID) ([]transfer.FileRecord, error) {
	return s.records[id], s.errs[id]
}

func (s stubRecords) WriteRecords(context.Context, domain.VaultID, []transfer.FileRecord) error {
	return nil
}

type stubLocker struct {
	errs map[domain.VaultID]error
}

func (s stubLocker) LockVault(_ context.Context, id domain.VaultID) (func(), error) {
	if err := s.errs[id]; err != nil {
		return nil, err
	}
	return func() {}, nil
}

func (s stubLocker) LockPass(ctx context.Context, id domain.VaultID) (context.Context, func(), error) {
	unlock, err := s.LockVault(ctx, id)
	return ctx, unlock, err
}

func (s stubLocker) CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error) {
	return s.LockVault(ctx, id)
}

func (s stubLocker) IsLocked(domain.VaultID) bool { return false }

func TestDropOrphans_HandlesErrorsAndEdgeCases(t *testing.T) {
	boom := errors.New("boom")
	otherErr := errors.New("other")

	t.Run("GetVaults error", func(t *testing.T) {
		uc := droporphans.NewDropOrphans(droporphans.Deps{Host: stubHost{vaultsErr: boom}})
		if err := uc.Execute(t.Context()); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want boom", err)
		}
	})

	t.Run("skips recorded and downloaded files, removes unrecorded absent file", func(t *testing.T) {
		tr := &stubTransfers{}
		uc := droporphans.NewDropOrphans(droporphans.Deps{
			Host: stubHost{
				vaults: []domain.Vault{{ID: "v1"}},
				absent: map[domain.VaultID]ports.Absent{
					"v1": stubAbsent{files: []host.AbsentFile{
						{Path: "recorded.pdf"},
						{Path: "downloaded.pdf"},
						{Path: "orphan.pdf"},
					}},
				},
				files: map[domain.VaultID]ports.Files{
					"v1": stubFiles{errs: map[string]error{
						"downloaded.pdf": nil,
						"orphan.pdf":     host.ErrFileAbsent,
					}},
				},
				transfers: map[domain.VaultID]ports.Transfers{"v1": tr},
			},
			Records: stubRecords{records: map[domain.VaultID][]transfer.FileRecord{
				"v1": {{Path: "recorded.pdf"}},
			}},
			Locker: stubLocker{},
		})
		if err := uc.Execute(t.Context()); err != nil {
			t.Fatalf("Execute error: %v", err)
		}
		if len(tr.removed) != 1 || tr.removed[0] != "orphan.pdf" {
			t.Fatalf("removed = %v, want [orphan.pdf]", tr.removed)
		}
	})

	t.Run("LockVault, ListAbsentFiles, ReadRecords, StatFile, and RemoveFile errors", func(t *testing.T) {
		trRemoveFail := &stubTransfers{errs: map[string]error{"gone.md": host.ErrNotExist, "bad.md": otherErr}}
		h := stubHost{
			vaults: []domain.Vault{
				{ID: "v-lock"},
				{ID: "v-absent-err"},
				{ID: "v-empty"},
				{ID: "v-records-err"},
				{ID: "v-stat-err"},
				{ID: "v-remove"},
			},
			absent: map[domain.VaultID]ports.Absent{
				"v-absent-err":  stubAbsent{err: boom},
				"v-empty":       stubAbsent{files: nil},
				"v-records-err": stubAbsent{files: []host.AbsentFile{{Path: "a.md"}}},
				"v-stat-err":    stubAbsent{files: []host.AbsentFile{{Path: "a.md"}}},
				"v-remove": stubAbsent{files: []host.AbsentFile{
					{Path: "gone.md"},
					{Path: "bad.md"},
				}},
			},
			files: map[domain.VaultID]ports.Files{
				"v-stat-err": stubFiles{errs: map[string]error{"a.md": boom}},
				"v-remove": stubFiles{errs: map[string]error{
					"gone.md": host.ErrNotExist,
					"bad.md":  host.ErrFileAbsent,
				}},
			},
			transfers: map[domain.VaultID]ports.Transfers{
				"v-remove": trRemoveFail,
			},
		}
		uc := droporphans.NewDropOrphans(droporphans.Deps{
			Host:    h,
			Records: stubRecords{errs: map[domain.VaultID]error{"v-records-err": boom}},
			Locker:  stubLocker{errs: map[domain.VaultID]error{"v-lock": boom}},
		})

		err := uc.Execute(t.Context())
		if err == nil {
			t.Fatal("expected joined error, got nil")
		}
		if !errors.Is(err, boom) || !errors.Is(err, otherErr) {
			t.Fatalf("err = %v, want boom and otherErr", err)
		}
		for _, want := range []string{"v-lock", "v-absent-err", "v-records-err", "v-stat-err", "v-remove", "bad.md"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("err %q missing %q", err.Error(), want)
			}
		}
		if len(trRemoveFail.removed) != 2 {
			t.Errorf("removed = %v, want both gone.md and bad.md attempted", trRemoveFail.removed)
		}
	})
}

func TestLoop_WarnsOnErrorUnlessCanceledAndReturnsContextError(t *testing.T) {
	boom := errors.New("boom")

	t.Run("warns on drop error while context is active", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var warnedMsg string
		var warnedErr error
		loop := droporphans.NewLoop(
			droporphans.NewDropOrphans(droporphans.Deps{Host: stubHost{vaultsErr: boom}}),
			func(msg string, err error) {
				warnedMsg = msg
				warnedErr = err
				cancel()
			},
		)
		if err := loop.Execute(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute = %v, want context.Canceled", err)
		}
		if warnedMsg == "" || !errors.Is(warnedErr, boom) {
			t.Fatalf("warn = (%q, %v), want message and boom", warnedMsg, warnedErr)
		}
	})

	t.Run("does not warn when context is already canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		warned := false
		loop := droporphans.NewLoop(
			droporphans.NewDropOrphans(droporphans.Deps{Host: stubHost{vaultsErr: boom}}),
			func(string, error) { warned = true },
		)
		if err := loop.Execute(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute = %v, want context.Canceled", err)
		}
		if warned {
			t.Error("warn should not be called when context is already canceled")
		}
	})

	t.Run("does not warn on success", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		warned := false
		loop := droporphans.NewLoop(
			droporphans.NewDropOrphans(droporphans.Deps{Host: stubHost{}}),
			func(string, error) { warned = true },
		)
		if err := loop.Execute(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute = %v, want context.Canceled", err)
		}
		if warned {
			t.Error("warn should not be called on success")
		}
	})
}
