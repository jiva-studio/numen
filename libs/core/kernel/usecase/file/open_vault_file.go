package file

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ErrNoVaultNamed is an address that names a vault this installation does not hold.
var ErrNoVaultNamed = errors.New("no vault of that name")

// MediaTyper returns the media type a path is served under, or nothing where it has none.
type MediaTyper interface {
	Execute(path string) string
}

func findVault(find vaultport.VaultLookup, showing domain.Vault, id string) (domain.Vault, error) {
	if string(showing.ID) == id {
		return showing, nil
	}
	if find == nil {
		return domain.Vault{}, ErrNoVaultNamed
	}
	found, err := vaultdomain.FindByName(id, find.FindVault)
	if err != nil {
		return domain.Vault{}, ErrNoVaultNamed
	}
	return found, nil
}

func getMediaType(types MediaTyper, path string) string {
	if types == nil {
		return ""
	}
	return types.Execute(path)
}

// VaultFile is a file open to read, the media type it is served under and whether the window shows it rather
// than downloads it.
type VaultFile struct {
	OpenedFile
	MediaType     string
	IsShownInline bool
}

// OpenVaultFile opens a file of the vault an address names, or a file in the store of a plugin of it.
type OpenVaultFile struct {
	find       vaultport.VaultLookup
	open       *OpenFile
	openPlugin pluginFileOpener
	types      MediaTyper
	readers    contenttypeport.ReaderTypes
}

// NewOpenVaultFile returns the use case over the registry of vaults, the opening of a file, the opening of a
// file of a plugin, which may be nothing, the table of media types and the types the readers declare, which
// may be nothing.
func NewOpenVaultFile(find vaultport.VaultLookup, open *OpenFile, openPlugin *OpenPluginFile, types MediaTyper, readers contenttypeport.ReaderTypes) *OpenVaultFile {
	return &OpenVaultFile{find: find, open: open, openPlugin: getPluginFileOpener(openPlugin), types: types, readers: readers}
}

// Execute opens the file at the path of the vault with the id, which is the vault the window shows or a
// registered one; any other id is ErrNoVaultNamed. The caller closes the body. See OpenFile.Execute for the
// file stat.
func (u *OpenVaultFile) Execute(ctx context.Context, showing domain.Vault, id, path string, named domain.FileStat) (VaultFile, error) {
	target, err := findVault(u.find, showing, id)
	if err != nil {
		return VaultFile{}, err
	}
	opened, err := u.open.Execute(ctx, target, path, named)
	if err != nil {
		return VaultFile{}, err
	}
	return u.createVaultFile(opened), nil
}

// ExecuteLatest opens the file at the path of the vault shown, as it is now. The caller closes the body.
func (u *OpenVaultFile) ExecuteLatest(ctx context.Context, shown domain.Vault, path string) (VaultFile, error) {
	opened, err := u.open.ExecuteLatest(ctx, shown, path)
	if err != nil {
		return VaultFile{}, err
	}
	return u.createVaultFile(opened), nil
}

// VaultPluginFile is a file of a plugin's store open to read and the media type it is served under.
type VaultPluginFile struct {
	PluginFile
	MediaType string
}

// ExecutePluginFile opens the file at the path in the store of the plugin of the vault with the id, which is the vault
// the window shows or a registered one; any other id is ErrNoVaultNamed. The caller closes the body.
func (u *OpenVaultFile) ExecutePluginFile(ctx context.Context, showing domain.Vault, id, pluginID, path string) (VaultPluginFile, error) {
	target, err := findVault(u.find, showing, id)
	if err != nil {
		return VaultPluginFile{}, err
	}
	opened, err := u.openPlugin.Execute(ctx, target, pluginID, path)
	if err != nil {
		return VaultPluginFile{}, err
	}
	return VaultPluginFile{PluginFile: opened, MediaType: getMediaType(u.types, path)}, nil
}

func (u *OpenVaultFile) createVaultFile(opened OpenedFile) VaultFile {
	mediaType := getMediaType(u.types, opened.Path)
	var readerTypes []domain.ContentType
	if u.readers != nil {
		readerTypes = u.readers.ListReaderTypes()
	}
	return VaultFile{OpenedFile: opened, MediaType: mediaType, IsShownInline: contenttype.IsShownInline(domain.ContentType(mediaType), readerTypes)}
}
