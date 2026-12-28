package syncvault_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

func (p *pair) syncRenameAndChange(t *testing.T, isRenameFirst bool) {
	t.Helper()
	if isRenameFirst {
		sync(t, p.a, source)
	}
	sync(t, p.b, target)
	for range 2 {
		sync(t, p.a, source)
		p.a.Clock.Advance(time.Minute)
	}
	sync(t, p.b, target)
}

func getSyncOrders() map[string]bool {
	return map[string]bool{"the rename arrives first": true, "the change arrives first": false}
}

func TestSyncVault_AFileRenamedHereAndChangedThereIsOneFileInEitherOrder(t *testing.T) {
	for name, paths := range map[string][2]string{
		"note":         {"Shopping list.md", "Groceries.md"},
		"another kind": {"Papers/Report.pdf", "Papers/Summary.pdf"},
		"letter case":  {"Shopping list.md", "shopping list.md"},
	} {
		t.Run(name, func(t *testing.T) {
			for order, isRenameFirst := range getSyncOrders() {
				t.Run(order, func(t *testing.T) {
					from, to := paths[0], paths[1]
					p := newPair(t)
					p.a.WriteNote(source, from, "milk")
					sync(t, p.a, source)
					sync(t, p.b, target)
					if _, err := p.a.Vaults.With(source).MoveFile(t.Context(), from, to, nil); err != nil {
						t.Fatal(err)
					}
					p.b.WriteNote(target, from, "eggs")

					p.syncRenameAndChange(t, isRenameFirst)

					wantNote(t, p.a, source, to, "eggs")
					wantNote(t, p.b, target, to, "eggs")
					wantNoFile(t, p.a, source, from)
					wantNoFile(t, p.b, target, from)
					if live := p.getLiveHeads(t); len(live) != 1 {
						t.Errorf("live files on the server = %d, want one", len(live))
					}
				})
			}
		})
	}
}

func TestSyncVault_AFileOfAMovedFolderChangedThereIsOneFileInEitherOrder(t *testing.T) {
	for order, isRenameFirst := range getSyncOrders() {
		t.Run(order, func(t *testing.T) {
			p := newPair(t)
			p.a.WriteNote(source, "Food/Shopping list.md", "milk")
			p.a.WriteNote(source, "Food/Menu.pdf", "menu bytes")
			sync(t, p.a, source)
			sync(t, p.b, target)
			if _, err := p.a.Vaults.With(source).MoveFile(t.Context(), "Food", "Meals", nil); err != nil {
				t.Fatal(err)
			}
			p.b.WriteNote(target, "Food/Shopping list.md", "eggs")

			p.syncRenameAndChange(t, isRenameFirst)

			for vault, c := range map[domain.VaultID]*synctest.Computer{source: p.a, target: p.b} {
				wantNote(t, c, vault, "Meals/Shopping list.md", "eggs")
				wantNote(t, c, vault, "Meals/Menu.pdf", "menu bytes")
				wantNoFile(t, c, vault, "Food/Shopping list.md")
			}
			if live := p.getLiveHeads(t); len(live) != 2 {
				t.Errorf("live files on the server = %d, want two", len(live))
			}
		})
	}
}

func TestSyncVault_AFileRenamedAndChangedHereAndChangedThereKeepsBothTexts(t *testing.T) {
	for order, isRenameFirst := range getSyncOrders() {
		t.Run(order, func(t *testing.T) {
			p := newPair(t)
			p.a.WriteNote(source, "Shopping list.md", "milk")
			sync(t, p.a, source)
			sync(t, p.b, target)
			if _, err := p.a.Vaults.With(source).MoveFile(t.Context(), "Shopping list.md", "Groceries.md", nil); err != nil {
				t.Fatal(err)
			}
			p.a.WriteNote(source, "Groceries.md", "bread")
			p.b.WriteNote(target, "Shopping list.md", "eggs")

			p.syncRenameAndChange(t, isRenameFirst)

			wantNote(t, p.a, source, "Groceries.md", "bread")
			wantNote(t, p.b, target, "Groceries.md", "bread")
			wantNote(t, p.a, source, "Shopping list.md", "eggs")
			wantNote(t, p.b, target, "Shopping list.md", "eggs")
		})
	}
}
