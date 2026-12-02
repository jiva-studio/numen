package vaults_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/vaults"
)

type stubVaultSelector struct {
	getVaultFn  func(ctx context.Context) (domain.Vault, error)
	getVaultsFn func(ctx context.Context) ([]domain.Vault, error)
}

func (s *stubVaultSelector) GetVault(ctx context.Context) (domain.Vault, error) {
	if s.getVaultFn != nil {
		return s.getVaultFn(ctx)
	}
	return domain.Vault{}, nil
}

func (s *stubVaultSelector) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	if s.getVaultsFn != nil {
		return s.getVaultsFn(ctx)
	}
	return nil, nil
}

type stubNoteLookup struct {
	listPathsOfTypeFn func(ctx context.Context, noteType domain.NoteType) ([]string, error)
}

func (s *stubNoteLookup) GetNotes(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
	return map[string]domain.NoteRef{}, nil
}

func (s *stubNoteLookup) ListNamedPaths(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}

func (s *stubNoteLookup) ListPathsOfType(ctx context.Context, noteType domain.NoteType) ([]string, error) {
	if s.listPathsOfTypeFn != nil {
		return s.listPathsOfTypeFn(ctx, noteType)
	}
	return nil, nil
}

type stubVaultList struct {
	listFn   func(ctx context.Context) ([]host.VaultEntry, error)
	addFn    func(ctx context.Context, root, name string) (domain.Vault, error)
	renameFn func(ctx context.Context, id domain.VaultID, name string) (domain.Vault, error)
	removeFn func(ctx context.Context, id domain.VaultID) (string, error)
	openFn   func(ctx context.Context, id domain.VaultID) error
}

func (s *stubVaultList) GetVaultList(ctx context.Context) ([]host.VaultEntry, error) {
	if s.listFn != nil {
		return s.listFn(ctx)
	}
	return nil, nil
}

func (s *stubVaultList) AddVault(ctx context.Context, root, name string) (domain.Vault, error) {
	if s.addFn != nil {
		return s.addFn(ctx, root, name)
	}
	return domain.Vault{}, nil
}

func (s *stubVaultList) RenameVault(ctx context.Context, id domain.VaultID, name string) (domain.Vault, error) {
	if s.renameFn != nil {
		return s.renameFn(ctx, id, name)
	}
	return domain.Vault{}, nil
}

func (s *stubVaultList) RemoveVault(ctx context.Context, id domain.VaultID) (string, error) {
	if s.removeFn != nil {
		return s.removeFn(ctx, id)
	}
	return "", nil
}

func (s *stubVaultList) OpenVault(ctx context.Context, id domain.VaultID) error {
	if s.openFn != nil {
		return s.openFn(ctx, id)
	}
	return nil
}

func TestGetAndList(t *testing.T) {
	v1 := domain.Vault{ID: "v1", Name: "Main", Path: "/vaults/main"}
	v2 := domain.Vault{ID: "v2", Name: "Archive", Path: "/vaults/archive"}
	errVault := errors.New("vault error")
	errList := errors.New("list error")

	t.Run("Get returns current vault info and note count", func(t *testing.T) {
		open := func(id domain.VaultID) vaults.Vault {
			if id != "v1" {
				t.Fatalf("open id = %q, want v1", id)
			}
			return vaults.Vault{
				Selector: &stubVaultSelector{getVaultFn: func(_ context.Context) (domain.Vault, error) { return v1, nil }},
				Notes: &stubNoteLookup{
					listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
						return []string{"a.md", "b.md"}, nil
					},
				},
			}
		}
		uc := vaults.New("v1", nil, open)
		got, err := uc.Get(t.Context(), "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.ID != "v1" || got.NoteCount != 2 {
			t.Fatalf("got %+v, want v1 with 2 notes", got)
		}
	})

	t.Run("Get by address resolves target vault and defaults note count to 0 on lookup error", func(t *testing.T) {
		list := &stubVaultList{
			listFn: func(_ context.Context) ([]host.VaultEntry, error) {
				return []host.VaultEntry{{Vault: v1}, {Vault: v2}}, nil
			},
		}
		open := func(id domain.VaultID) vaults.Vault {
			return vaults.Vault{
				Selector: &stubVaultSelector{getVaultFn: func(_ context.Context) (domain.Vault, error) {
					if id == "v2" {
						return v2, nil
					}
					return v1, nil
				}},
				Notes: &stubNoteLookup{
					listPathsOfTypeFn: func(_ context.Context, _ domain.NoteType) ([]string, error) {
						return nil, errors.New("count error")
					},
				},
			}
		}
		uc := vaults.New("v1", list, open)
		got, err := uc.Get(t.Context(), "Archive")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got.ID != "v2" || got.NoteCount != 0 {
			t.Fatalf("got %+v, want v2 with 0 notes", got)
		}
	})

	t.Run("Get propagates find and GetVault errors", func(t *testing.T) {
		list := &stubVaultList{
			listFn: func(_ context.Context) ([]host.VaultEntry, error) {
				return []host.VaultEntry{{Vault: v1}}, nil
			},
		}
		open := func(_ domain.VaultID) vaults.Vault {
			return vaults.Vault{
				Selector: &stubVaultSelector{getVaultFn: func(_ context.Context) (domain.Vault, error) { return domain.Vault{}, errVault }},
				Notes:    &stubNoteLookup{},
			}
		}
		uc := vaults.New("v1", list, open)
		if _, err := uc.Get(t.Context(), "nonexistent"); err == nil || !strings.Contains(err.Error(), "unknown vault") {
			t.Fatalf("got error %v, want unknown vault error", err)
		}
		if _, err := uc.Get(t.Context(), ""); !errors.Is(err, errVault) {
			t.Fatalf("got error %v, want %v", err, errVault)
		}
	})

	t.Run("List uses VaultList when present and falls back to Selector.GetVaults when nil", func(t *testing.T) {
		list := &stubVaultList{
			listFn: func(_ context.Context) ([]host.VaultEntry, error) {
				return []host.VaultEntry{{Vault: v1}, {Vault: v2, IsMissing: true}}, nil
			},
		}
		uc := vaults.New("v1", list, nil)
		entries, err := uc.List(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 2 || !entries[0].IsCurrent || entries[1].IsCurrent || !entries[1].IsMissing {
			t.Fatalf("unexpected entries: %+v", entries)
		}

		open := func(_ domain.VaultID) vaults.Vault {
			return vaults.Vault{
				Selector: &stubVaultSelector{getVaultsFn: func(_ context.Context) ([]domain.Vault, error) {
					return []domain.Vault{v1, v2}, nil
				}},
			}
		}
		ucNoList := vaults.New("v2", nil, open)
		entries, err = ucNoList.List(t.Context())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(entries) != 2 || entries[0].IsCurrent || !entries[1].IsCurrent {
			t.Fatalf("unexpected fallback entries: %+v", entries)
		}

		openErr := func(_ domain.VaultID) vaults.Vault {
			return vaults.Vault{
				Selector: &stubVaultSelector{getVaultsFn: func(_ context.Context) ([]domain.Vault, error) {
					return nil, errList
				}},
			}
		}
		ucErr := vaults.New("v1", nil, openErr)
		if _, err := ucErr.List(t.Context()); !errors.Is(err, errList) {
			t.Fatalf("got error %v, want %v", err, errList)
		}
	})
}

func TestManageVaults(t *testing.T) {
	v1 := domain.Vault{ID: "v1", Name: "Main", Path: "/vaults/main"}
	v2 := domain.Vault{ID: "v2", Name: "Archive", Path: "/vaults/archive"}
	errOpen := errors.New("open failed")
	errEntries := errors.New("entries failed")

	list := &stubVaultList{
		listFn: func(_ context.Context) ([]host.VaultEntry, error) {
			return []host.VaultEntry{{Vault: v1}, {Vault: v2}}, nil
		},
		addFn: func(_ context.Context, root, name string) (domain.Vault, error) {
			return domain.Vault{ID: "v3", Name: name, Path: root}, nil
		},
		renameFn: func(_ context.Context, id domain.VaultID, name string) (domain.Vault, error) {
			return domain.Vault{ID: id, Name: name, Path: v2.Path}, nil
		},
		removeFn: func(_ context.Context, _ domain.VaultID) (string, error) {
			return v2.Path, nil
		},
		openFn: func(_ context.Context, _ domain.VaultID) error {
			return nil
		},
	}
	uc := vaults.New("v1", list, nil)

	t.Run("Add delegates to VaultList", func(t *testing.T) {
		got, err := uc.Add(t.Context(), "/vaults/new", "New")
		if err != nil || got.ID != "v3" || got.Name != "New" {
			t.Fatalf("Add = (%+v, %v)", got, err)
		}
	})

	t.Run("Rename validates address and delegates", func(t *testing.T) {
		if _, err := uc.Rename(t.Context(), "   ", "Renamed"); err == nil {
			t.Fatal("expected error for empty address")
		}
		got, err := uc.Rename(t.Context(), "Archive", "Renamed")
		if err != nil || got.ID != "v2" || got.Name != "Renamed" {
			t.Fatalf("Rename = (%+v, %v)", got, err)
		}
	})

	t.Run("Remove rejects current vault and removes other vault", func(t *testing.T) {
		if _, err := uc.Remove(t.Context(), "Main"); err == nil || !strings.Contains(err.Error(), "current vault") {
			t.Fatalf("got error %v, want current vault error", err)
		}
		if _, err := uc.Remove(t.Context(), "missing"); err == nil {
			t.Fatal("expected error for unknown vault")
		}
		folder, err := uc.Remove(t.Context(), "Archive")
		if err != nil || folder != "/vaults/archive" {
			t.Fatalf("Remove = (%q, %v), want /vaults/archive", folder, err)
		}
	})

	t.Run("Open rejects current vault, handles OpenVault error, and opens other vault", func(t *testing.T) {
		if _, err := uc.Open(t.Context(), "Main"); err == nil || !strings.Contains(err.Error(), "current vault") {
			t.Fatalf("got error %v, want current vault error", err)
		}
		got, err := uc.Open(t.Context(), "Archive")
		if err != nil || got.ID != "v2" {
			t.Fatalf("Open = (%+v, %v), want v2", got, err)
		}

		failOpen := &stubVaultList{
			listFn: list.listFn,
			openFn: func(_ context.Context, _ domain.VaultID) error { return errOpen },
		}
		ucFail := vaults.New("v1", failOpen, nil)
		if _, err := ucFail.Open(t.Context(), "Archive"); !errors.Is(err, errOpen) {
			t.Fatalf("got error %v, want %v", err, errOpen)
		}

		failEntries := &stubVaultList{
			listFn: func(_ context.Context) ([]host.VaultEntry, error) { return nil, errEntries },
		}
		ucEntries := vaults.New("v1", failEntries, nil)
		if _, err := ucEntries.Rename(t.Context(), "Archive", "X"); !errors.Is(err, errEntries) {
			t.Fatalf("got error %v, want %v", err, errEntries)
		}
	})
}
