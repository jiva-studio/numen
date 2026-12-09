package vault

import (
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/pathscope"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// HomeFolder locates the person's home folder on this machine.
type HomeFolder interface {
	GetHomeFolder() (string, error)
}

// Add registers a folder as a vault known to this installation: the folder is
// given an identity that stays with it, then that identity is recorded here.
// A folder is recognized after it moves by the identity it carries.
// A name already used by another vault gets a number appended.
type Add struct {
	identity vaultport.VaultIdentity
	vaults   vaultport.VaultList
	lookup   vaultport.VaultLookup
	saver    vaultport.VaultSaver
	now      machineport.Clock
	home     HomeFolder
}

// NewAdd is what turns a folder into a vault: what writes and reads the
// identity the folder carries, the list this installation keeps, when this
// is happening, and where the person's home folder lives.
func NewAdd(
	identity vaultport.VaultIdentity, vaults vaultport.VaultList, lookup vaultport.VaultLookup, saver vaultport.VaultSaver,
	now machineport.Clock, home HomeFolder,
) Add {
	return Add{identity: identity, vaults: vaults, lookup: lookup, saver: saver, now: now, home: home}
}

// Execute requires an absolute path. Resolving one against the process working
// directory is the caller's responsibility; a use case must not depend on where it
// was invoked from.
func (u Add) Execute(root, name string) (domain.Vault, error) {
	return u.add(root, name, "")
}

// ExecuteManaged is Execute for a vault that only the plugin with the id managedBy writes. The attribute is stored
// with the vault on the list. It is given only to a folder that is no vault yet: a folder that carries a vault
// identity is refused with ErrManagedExisting, so a plugin cannot take a vault of the person.
func (u Add) ExecuteManaged(root, name, managedBy string) (domain.Vault, error) {
	return u.add(root, name, managedBy)
}

func (u Add) add(root, name, managedBy string) (domain.Vault, error) {
	if !pathscope.IsAbsolute(root) {
		return domain.Vault{}, fmt.Errorf("%s is not an absolute path", root)
	}
	// One folder has one name here, whichever route reached it, and which
	// routes lead to it is the machine's to say.
	root = u.identity.GetName(root)
	if err := u.checkPathAllowed(root); err != nil {
		return domain.Vault{}, err
	}
	if err := u.identity.CheckReadable(root); err != nil {
		return domain.Vault{}, domain.NewDetailError(fmt.Sprintf("%s cannot be read as a vault: %v", root, err), vaultdomain.ErrUnreadable, err)
	}

	target, err := u.vaults.List()
	if err != nil {
		return domain.Vault{}, err
	}
	recognized := domain.Vaults(target)
	if err := recognized.CheckOverlap(root); err != nil {
		return domain.Vault{}, err
	}

	if err := u.checkNew(root, managedBy); err != nil {
		return domain.Vault{}, err
	}

	id, err := u.identity.EnsureIdentity(root, u.now.Now())
	if err != nil {
		return domain.Vault{}, fmt.Errorf("%s cannot be given a vault identity: %w", root, err)
	}

	// This identity may already be registered elsewhere, as either a move or a copy.
	// A move is ordinary, and is why identity does not depend on the path; a copy
	// cannot be indexed, because two folders claiming one identity would write each
	// other's notes under the same rows.
	//
	// They are distinguished by checking whether the old location still carries this
	// identity: if so, both exist and it is a copy.
	existing, found, err := u.lookup.FindVault(string(id))
	if err != nil {
		return domain.Vault{}, err
	}
	if err := u.checkNotCopy(id, root, existing, found); err != nil {
		return domain.Vault{}, err
	}

	v := domain.Vault{ID: id, Name: name, Path: root, ManagedBy: getManager(existing, found, managedBy)}
	if v.Name == "" {
		// The folder name is what the user already calls this collection.
		v.Name = pathscope.GetBaseName(root)
	}
	v.Name = recognized.FreeName(v.Name, v.ID)
	if err := u.saver.Save(v); err != nil {
		return domain.Vault{}, err
	}
	return v, nil
}

func (u Add) checkPathAllowed(root string) error {
	home, err := u.home.GetHomeFolder()
	if err != nil {
		return err
	}
	return vaultdomain.CheckVaultPath(root, u.identity.GetName(home))
}

func (u Add) checkNew(root, managedBy string) error {
	if managedBy == "" {
		return nil
	}
	_, carriesIt, err := u.identity.GetVaultID(root)
	if err != nil {
		return err
	}
	if carriesIt {
		return domain.NewDetailError(fmt.Sprintf("%s is a vault already", root), vaultdomain.ErrManagedExisting)
	}
	return nil
}

func (u Add) checkNotCopy(id domain.VaultID, root string, existing domain.Vault, found bool) error {
	if !found || existing.Path == root {
		return nil
	}
	oldPath := existing.Path
	stillThere, carriesIt, err := u.identity.GetVaultID(oldPath)
	if err != nil {
		return err
	}
	if carriesIt && stillThere == id {
		return domain.NewDetailError(fmt.Sprintf(
			"%s is a copy of the vault at %s; delete the service folder of %s to add it as a separate vault",
			root, oldPath, root), vaultdomain.ErrCopy)
	}
	return nil
}

func getManager(existing domain.Vault, found bool, managedBy string) string {
	if managedBy == "" && found {
		return existing.ManagedBy
	}
	return managedBy
}
