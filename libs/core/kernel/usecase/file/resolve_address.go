package file

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ResolveAddress finds the file an address names: plugin://<plugin id>/<path>, a file of that
// plugin's store of the vault, or any other text, a path of the vault.
type ResolveAddress struct {
	stat      *StatFile
	open      pluginFileOpener
	types     MediaTyper
	addresses FileLocator
}

// FileLocator gives the loopback address a file is loaded from, or nothing while the window has no
// socket that answers.
type FileLocator interface {
	GetMediaAddress(v domain.Vault, stat domain.FileStat) string
	GetPluginFileAddress(v domain.Vault, address Address, size int64) string
}

// ErrNoPluginFiles is a plugin:// address where the installation keeps no plugin stores.
var ErrNoPluginFiles = errors.New("the installation keeps no files of plugins")

// NewResolveAddress resolves the vault's files with stat and the plugins' files with open, names the
// media type of a file with types, which may be nothing, and locates the bytes with addresses; without
// open a plugin:// address is ErrNoPluginFiles.
func NewResolveAddress(stat *StatFile, open *OpenPluginFile, types MediaTyper, addresses FileLocator) *ResolveAddress {
	return &ResolveAddress{stat: stat, open: getPluginFileOpener(open), types: types, addresses: addresses}
}

// ResolvedFile is the file an address names: where its bytes are loaded from, and the media type it is
// played as, empty where none is known.
type ResolvedFile struct {
	Src       string
	MediaType string
}

// Execute resolves the address over the vault: a path of the vault is located by its stat, a plugin:// address by its size. A malformed address is ErrInvalidAddress, and a file
// that is not there the error of its store.
func (u *ResolveAddress) Execute(ctx context.Context, v domain.Vault, text string) (ResolvedFile, error) {
	address, err := ParseAddress(text)
	if err != nil {
		return ResolvedFile{}, err
	}
	if !address.IsPluginFile() {
		stat, err := u.stat.Execute(ctx, v, address.Path)
		if err != nil {
			return ResolvedFile{}, err
		}
		return ResolvedFile{Src: u.addresses.GetMediaAddress(v, stat), MediaType: getMediaType(u.types, address.Path)}, nil
	}
	opened, err := u.open.Execute(ctx, v, address.PluginID, address.Path)
	if err != nil {
		return ResolvedFile{}, err
	}
	if err := opened.Body.Close(); err != nil {
		return ResolvedFile{}, err
	}
	return ResolvedFile{Src: u.addresses.GetPluginFileAddress(v, address, opened.Size), MediaType: getMediaType(u.types, address.Path)}, nil
}
