package vaultswire_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/vaults"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/vaultswire"
)

type stubVaultSelector struct {
	vault domain.Vault
}

func (s *stubVaultSelector) GetVault(_ context.Context) (domain.Vault, error) { return s.vault, nil }
func (s *stubVaultSelector) GetVaults(_ context.Context) ([]domain.Vault, error) {
	return []domain.Vault{s.vault}, nil
}

type stubNoteLookup struct{}

func (s *stubNoteLookup) GetNotes(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
	return nil, nil
}
func (s *stubNoteLookup) ListNamedPaths(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}
func (s *stubNoteLookup) ListPathsOfType(_ context.Context, _ domain.NoteType) ([]string, error) {
	return []string{"a.md"}, nil
}

type stubVaultList struct {
	entries []host.VaultEntry
	err     error
}

func (s *stubVaultList) GetVaultList(_ context.Context) ([]host.VaultEntry, error) {
	return s.entries, s.err
}

func (s *stubVaultList) AddVault(_ context.Context, root, name string) (domain.Vault, error) {
	if s.err != nil {
		return domain.Vault{}, s.err
	}
	return domain.Vault{ID: "v3", Name: name, Path: root}, nil
}

func (s *stubVaultList) RenameVault(_ context.Context, id domain.VaultID, name string) (domain.Vault, error) {
	return domain.Vault{ID: id, Name: name, Path: "/vaults/archive"}, s.err
}

func (s *stubVaultList) RemoveVault(_ context.Context, _ domain.VaultID) (string, error) {
	return "/vaults/archive", s.err
}

func (s *stubVaultList) OpenVault(_ context.Context, _ domain.VaultID) error { return s.err }

func TestVaultsWireHandlers(t *testing.T) {
	v1 := domain.Vault{ID: "v1", Name: "Main", Path: "/vaults/main"}
	v2 := domain.Vault{ID: "v2", Name: "Archive", Path: "/vaults/archive"}
	open := func(_ domain.VaultID) vaults.Vault {
		return vaults.Vault{Selector: &stubVaultSelector{vault: v1}, Notes: &stubNoteLookup{}}
	}

	uc := vaults.New("v1", &stubVaultList{
		entries: []host.VaultEntry{{Vault: v1}, {Vault: v2, IsMissing: true}},
	}, open)

	getOut, err := vaultswire.GetVault(t.Context(), uc, api.VaultInfoInput{})
	if err != nil || getOut.ID != "v1" || getOut.NoteCount != 1 {
		t.Fatalf("GetVault = (%+v, %v)", getOut, err)
	}
	if _, err := vaultswire.GetVault(t.Context(), uc, api.VaultInfoInput{Vault: "missing"}); err == nil {
		t.Fatal("expected GetVault error for unknown vault")
	}

	listOut, err := vaultswire.ListVaults(t.Context(), uc, api.VaultListInput{})
	if err != nil || len(listOut.Vaults) != 2 || !listOut.Vaults[0].IsCurrent || !listOut.Vaults[1].IsMissing {
		t.Fatalf("ListVaults = (%+v, %v)", listOut, err)
	}

	addOut, err := vaultswire.AddVault(t.Context(), uc, api.VaultAddInput{Path: "/vaults/new", Name: "New"})
	if err != nil || addOut.ID != "v3" {
		t.Fatalf("AddVault = (%+v, %v)", addOut, err)
	}

	renOut, err := vaultswire.RenameVault(t.Context(), uc, api.VaultRenameInput{Vault: "Archive", Name: "Old"})
	if err != nil || renOut.ID != "v2" || renOut.Name != "Old" {
		t.Fatalf("RenameVault = (%+v, %v)", renOut, err)
	}
	if _, err := vaultswire.RenameVault(t.Context(), uc, api.VaultRenameInput{Vault: ""}); err == nil {
		t.Fatal("expected RenameVault error")
	}

	remOut, err := vaultswire.RemoveVault(t.Context(), uc, api.VaultRemoveInput{Vault: "Archive"})
	if err != nil || remOut.Path != "/vaults/archive" {
		t.Fatalf("RemoveVault = (%+v, %v)", remOut, err)
	}
	if _, err := vaultswire.RemoveVault(t.Context(), uc, api.VaultRemoveInput{Vault: "Main"}); err == nil {
		t.Fatal("expected RemoveVault error for current vault")
	}

	openOut, err := vaultswire.OpenVault(t.Context(), uc, api.VaultOpenInput{Vault: "Archive"})
	if err != nil || openOut.ID != "v2" {
		t.Fatalf("OpenVault = (%+v, %v)", openOut, err)
	}
	if _, err := vaultswire.OpenVault(t.Context(), uc, api.VaultOpenInput{Vault: "Main"}); err == nil {
		t.Fatal("expected OpenVault error for current vault")
	}

	ucFail := vaults.New("v1", &stubVaultList{err: errors.New("boom")}, open)
	if _, err := vaultswire.ListVaults(t.Context(), ucFail, api.VaultListInput{}); err == nil {
		t.Fatal("expected ListVaults error")
	}
	if _, err := vaultswire.AddVault(t.Context(), ucFail, api.VaultAddInput{Path: "/x", Name: "X"}); err == nil {
		t.Fatal("expected AddVault error")
	}
}
