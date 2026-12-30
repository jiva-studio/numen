package appstate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/shared/atomicfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// VaultRegistry is the list of vaults, kept in one file that every write
// rewrites whole. The mutex is held from reading that file to writing it back,
// so two writes in this process are one after the other.
//
// A vault inside the folder of that file is kept with a path relative to it: iOS
// gives the folder another path when the app is updated.
type VaultRegistry struct {
	mu   sync.Mutex
	path string
}

// Open uses the platform's configuration location.
func Open() (*VaultRegistry, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return OpenAt(filepath.Join(dir, "numen", "vaults.json")), nil
}

// OpenAt is Open with an explicit path, so tests do not touch the machine's
// real configuration.
func OpenAt(path string) *VaultRegistry { return &VaultRegistry{path: path} }

func (r *VaultRegistry) Path() string { return r.path }

// resolveFolder returns the folder of the file with its links resolved, as they
// are in the path of an added vault.
func (r *VaultRegistry) resolveFolder() (string, error) {
	folder, err := filepath.Abs(filepath.Dir(r.path))
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(folder)
}

func (r *VaultRegistry) load() (registryFile, error) {
	raw, err := os.ReadFile(r.path)
	if errors.Is(err, fs.ErrNotExist) {
		return registryFile{Version: 1}, nil
	}
	if err != nil {
		return registryFile{}, err
	}
	var f registryFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return registryFile{}, err
	}
	if f.Version == 0 {
		f.Version = 1
	}
	folder, err := r.resolveFolder()
	if err != nil {
		return registryFile{}, err
	}
	for i, v := range f.Vaults {
		if relative := filepath.FromSlash(v.Path); filepath.IsLocal(relative) {
			f.Vaults[i].Path = filepath.Join(folder, relative)
		}
	}
	return f, nil
}

func (r *VaultRegistry) save(f registryFile) error {
	if err := os.MkdirAll(filepath.Dir(r.path), privateDirMode); err != nil {
		return err
	}
	folder, err := r.resolveFolder()
	if err != nil {
		return err
	}
	f.Vaults = slices.Clone(f.Vaults)
	for i, v := range f.Vaults {
		if relative, err := filepath.Rel(folder, v.Path); err == nil && filepath.IsLocal(relative) {
			f.Vaults[i].Path = filepath.ToSlash(relative)
		}
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return atomicfile.WriteFile(r.path, bytes.NewReader(raw), privateFileMode)
}

func (r *VaultRegistry) List() ([]domain.Vault, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, err := r.load()
	if err != nil {
		return nil, err
	}
	vaults := make([]domain.Vault, len(f.Vaults))
	for i, v := range f.Vaults {
		vaults[i] = domain.Vault(v)
	}
	return vaults, nil
}

// Save records a vault. Saving the same identity again updates its path, which
// recognizes a moved vault: the identity stays with the folder, and the registry
// records the last known path.
func (r *VaultRegistry) Save(v domain.Vault) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, err := r.load()
	if err != nil {
		return err
	}
	for i := range f.Vaults {
		if f.Vaults[i].ID == v.ID {
			f.Vaults[i] = vaultEntry(v)
			return r.save(f)
		}
	}
	f.Vaults = append(f.Vaults, vaultEntry(v))
	return r.save(f)
}

// Remove takes a vault off the list. The folder and the identity inside it stay
// as they are. An identity the list does not hold is already off it.
func (r *VaultRegistry) Remove(id domain.VaultID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, err := r.load()
	if err != nil {
		return err
	}
	pos := slices.IndexFunc(f.Vaults, func(v vaultEntry) bool { return v.ID == id })
	if pos < 0 {
		return nil
	}
	f.Vaults = slices.Delete(f.Vaults, pos, pos+1)
	if f.LastID == id {
		f.LastID = ""
	}
	return r.save(f)
}

// already recorded writes nothing.
func (r *VaultRegistry) RecordOpened(id domain.VaultID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, err := r.load()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(f.Vaults, func(v vaultEntry) bool { return v.ID == id }) {
		return fmt.Errorf("no vault on the list has the identity %s", id)
	}
	if f.LastID == id {
		return nil
	}
	f.LastID = id
	return r.save(f)
}

// GetLastVault is the vault opened most recently. Nothing has been opened until a vault
// is recorded, and an identity that is empty on the list answers the same.
func (r *VaultRegistry) GetLastVault() (domain.Vault, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f, err := r.load()
	if err != nil {
		return domain.Vault{}, false, err
	}
	for _, v := range f.Vaults {
		if v.ID == f.LastID && f.LastID != "" {
			return domain.Vault(v), true, nil
		}
	}
	return domain.Vault{}, false, nil
}

// FindVault resolves what the user typed: an identity, a name, or a path. Nothing
// typed names no vault: an empty path is the folder this process was started
// in.
func (r *VaultRegistry) FindVault(nameOrPath string) (domain.Vault, bool, error) {
	if nameOrPath == "" {
		return domain.Vault{}, false, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	f, err := r.load()
	if err != nil {
		return domain.Vault{}, false, err
	}
	abs, err := filepath.Abs(nameOrPath)
	if err != nil {
		return domain.Vault{}, false, err
	}
	for _, v := range f.Vaults {
		if string(v.ID) == nameOrPath || domain.NormalizeName(v.Name) == domain.NormalizeName(nameOrPath) || v.Path == abs {
			return domain.Vault(v), true, nil
		}
	}
	return domain.Vault{}, false, nil
}

// UnopenedRegistry stands for a registry that could not be opened: every lookup fails with the reason.
type UnopenedRegistry struct{ Err error }

func (r UnopenedRegistry) FindVault(string) (domain.Vault, bool, error) {
	return domain.Vault{}, false, r.Err
}
