package vault_test

import (
	"context"
	"testing"

	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type tabsStore struct{ written []domain.Vault }

func (*tabsStore) ReadOpenTabs(context.Context, domain.Vault) (windowdomain.OpenTabs, error) {
	return windowdomain.OpenTabs{}, nil
}

func (s *tabsStore) WriteOpenTabs(_ context.Context, v domain.Vault, _ windowdomain.OpenTabs) error {
	s.written = append(s.written, v)
	return nil
}

func TestWriteOpenTabsKeepsTheTabsOfAVaultWithAPath(t *testing.T) {
	t.Parallel()
	store := &tabsStore{}

	err := vault.NewWriteOpenTabs(store).Execute(t.Context(), domain.Vault{ID: "v", Path: "/notes"}, windowdomain.OpenTabs{})

	if err != nil || len(store.written) != 1 {
		t.Errorf("written for %v, %v, want one write", store.written, err)
	}
}

func TestWriteOpenTabsWritesNothingForAVaultWithNoPath(t *testing.T) {
	t.Parallel()
	store := &tabsStore{}

	err := vault.NewWriteOpenTabs(store).Execute(t.Context(), domain.Vault{}, windowdomain.OpenTabs{})

	if err != nil || len(store.written) != 0 {
		t.Errorf("written for %v, %v, want no write", store.written, err)
	}
}
