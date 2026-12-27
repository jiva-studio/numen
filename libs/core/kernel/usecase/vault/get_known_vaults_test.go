package vault_test

import (
	"errors"
	"io/fs"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// theList is the vaults an installation holds, in memory: the rows, the
// last-opened vault, and how often the last-opened vault was queried.
type theList struct {
	rows      []domain.Vault
	last      domain.Vault
	isKept    bool
	requested int
	fails     error
}

func (l *theList) List() ([]domain.Vault, error) { return l.rows, l.fails }

func (l *theList) GetLastVault() (domain.Vault, bool, error) {
	l.requested++
	return l.last, l.isKept, l.fails
}

// folders are the vaults whose folder can be opened. Every other path answers
// the way a folder that has gone does.
type folders map[domain.VaultID]bool

func (f folders) Open(v domain.Vault) (vaultport.VaultReader, error) {
	if f[v.ID] {
		return nil, nil
	}
	return nil, fs.ErrNotExist
}

func twoRows() (*theList, folders) {
	return &theList{rows: []domain.Vault{
		{ID: "wren", Name: "Wren", Path: "/notes/wren"},
		{ID: "teal", Name: "Teal", Path: "/notes/teal"},
	}}, folders{"wren": true, "teal": true}
}

// Every vault on the list is answered with, in the order the list gives them.
func TestEveryVaultOnTheListIsKnown(t *testing.T) {
	t.Parallel()
	list, there := twoRows()

	recognized, err := registry.NewGetKnownVaults(list, list, there).Execute("")
	if err != nil {
		t.Fatal(err)
	}
	if len(recognized) != 2 {
		t.Fatalf("%d vaults of a list of two", len(recognized))
	}
	if recognized[0].Vault.ID != "wren" || recognized[1].Vault.ID != "teal" {
		t.Errorf("the list came back as %s then %s", recognized[0].Vault.ID, recognized[1].Vault.ID)
	}
	for _, one := range recognized {
		if one.IsMissing {
			t.Errorf("%s is where the list says it is and was called missing", one.Vault.ID)
		}
	}
}

// When no vault is specified as being worked, the last-opened vault is the
// current one: it is the vault the next window opens.
func TestTheVaultOpenedLastIsTheCurrentOne(t *testing.T) {
	t.Parallel()
	list, there := twoRows()
	list.last, list.isKept = list.rows[1], true

	recognized, err := registry.NewGetKnownVaults(list, list, there).Execute("")
	if err != nil {
		t.Fatal(err)
	}
	if recognized[1].IsCurrent {
		t.Error("a vault that was not opened last was called the current one")
	}
	if !recognized[0].IsCurrent {
		t.Error("the vault opened last is not the current one")
	}
}

// The current vault comes first and the rest follow as the list holds them.
func TestTheCurrentVaultReachesFirst(t *testing.T) {
	t.Parallel()
	all := []domain.Vault{{ID: "one"}, {ID: "two"}, {ID: "three"}}

	for name, c := range map[string]struct {
		last domain.VaultID
		want []string
	}{
		"one in the middle":    {"two", []string{"two", "one", "three"}},
		"the last of them":     {"three", []string{"three", "one", "two"}},
		"the first of them":    {"one", []string{"one", "two", "three"}},
		"none opened yet":      {"", []string{"one", "two", "three"}},
		"one the list dropped": {"four", []string{"one", "two", "three"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			list := &theList{rows: all, last: domain.Vault{ID: c.last}, isKept: c.last != ""}
			recognized, err := registry.NewGetKnownVaults(list, list, folders{}).Execute("")
			if err != nil {
				t.Fatal(err)
			}

			got := make([]string, 0, len(all))
			for _, one := range recognized {
				got = append(got, string(one.Vault.ID))
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("listed %v, want %v", got, c.want)
			}
		})
	}
}

// A caller working in a specific vault names it, and that takes precedence over what the list remembers.
func TestTheVaultBeingWorkedExistsOverWhatTheListRemembers(t *testing.T) {
	t.Parallel()
	list, there := twoRows()
	list.last, list.isKept = list.rows[1], true

	recognized, err := registry.NewGetKnownVaults(list, list, there).Execute("wren")
	if err != nil {
		t.Fatal(err)
	}
	if !recognized[0].IsCurrent || recognized[1].IsCurrent {
		t.Error("the vault being worked is not the current one")
	}
	if list.requested != 0 {
		t.Errorf("the list was asked what was opened last %d times", list.requested)
	}
}

// Nothing is current when the list has never been opened and no vault is
// specified as being worked.
func TestAListWithNoOpenedVaultHasNoCurrentVault(t *testing.T) {
	t.Parallel()
	list, there := twoRows()

	recognized, err := registry.NewGetKnownVaults(list, list, there).Execute("")
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range recognized {
		if one.IsCurrent {
			t.Errorf("%s is current on a list nobody has opened", one.Vault.ID)
		}
	}
}

// A folder that cannot be read is marked missing, and the vault stays on the
// list: it is removed only by an explicit request.
func TestAVaultWhoseFolderHasMissingIsMarkedAndStays(t *testing.T) {
	t.Parallel()
	list, _ := twoRows()

	recognized, err := registry.NewGetKnownVaults(list, list, folders{"wren": true}).Execute("")
	if err != nil {
		t.Fatal(err)
	}
	if len(recognized) != 2 {
		t.Fatalf("%d vaults after one folder went", len(recognized))
	}
	if recognized[0].IsMissing {
		t.Error("a folder that is there was called missing")
	}
	if !recognized[1].IsMissing {
		t.Error("a folder that has gone was not called missing")
	}
}

// An empty list contains no vaults, and the last-opened vault is not queried:
// there is nothing for the result to describe.
func TestAnEmptyListIsNoVaults(t *testing.T) {
	t.Parallel()
	list := &theList{}

	recognized, err := registry.NewGetKnownVaults(list, list, folders{}).Execute("")
	if err != nil {
		t.Fatal(err)
	}
	if len(recognized) != 0 {
		t.Errorf("%d vaults on an empty list", len(recognized))
	}
	if list.requested != 0 {
		t.Errorf("the list was asked what was opened last %d times", list.requested)
	}
}

// A list that cannot be read is the answer, and no half of one is given.
func TestAListThatCannotBeReadIsTheAnswer(t *testing.T) {
	t.Parallel()
	broken := errors.New("the list is not readable")
	list := &theList{rows: []domain.Vault{{ID: "wren"}}, fails: broken}

	recognized, err := registry.NewGetKnownVaults(list, list, folders{}).Execute("wren")
	if !errors.Is(err, broken) {
		t.Fatalf("got %v", err)
	}
	if recognized != nil {
		t.Errorf("%d vaults came back with the failure", len(recognized))
	}
}

// forgetful is a list that cannot say which one was opened last.
type forgetful struct {
	err error
}

func (f forgetful) GetLastVault() (domain.Vault, bool, error) { return domain.Vault{}, false, f.err }

// Which vault was opened last that cannot be read is an error, and no vault is
// answered with.
func TestTheLastVaultThatCannotBeReadIsAnError(t *testing.T) {
	t.Parallel()
	list, there := twoRows()
	cannot := errors.New("the last vault cannot be read")

	recognized, err := registry.NewGetKnownVaults(list, forgetful{err: cannot}, there).Execute("")
	if !errors.Is(err, cannot) {
		t.Fatalf("got %v", err)
	}
	if recognized != nil {
		t.Errorf("the vaults came back with the error: %v", recognized)
	}
}

// Where no vault is named as in use and none was opened last, no vault is the
// current one, whatever identity it carries.
func TestNoVaultIsCurrentWhereNoneIsNamedAndNoneWasOpened(t *testing.T) {
	t.Parallel()
	list := &theList{rows: []domain.Vault{{ID: "", Name: "Nameless", Path: "/notes/nameless"}}}

	recognized, err := registry.NewGetKnownVaults(list, list, folders{"": true}).Execute("")
	if err != nil {
		t.Fatal(err)
	}
	if len(recognized) != 1 {
		t.Fatalf("%d vaults of a list of one", len(recognized))
	}
	if recognized[0].IsCurrent {
		t.Error("a vault was called current when unnamed one")
	}
}
