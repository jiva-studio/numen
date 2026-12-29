// Package vaultwiring wires the vaults of an installation: the index, the notes, the text versions and indexing.
package vaultwiring

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/naming"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/entropy"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwatch"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/trash"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/check"
	vaultregistry "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
)

// Clock is the clock and the timer of an installation.
type Clock interface {
	machineport.Clock
	machineport.Timer
}

// Parts holds the filesystem ports and indexing callbacks of an installation.
type Parts struct {
	IndexPath     string
	RegistryPath  string
	Options       vaultconfig.Options
	Readers       vaultport.VaultReaders
	Writers       vaultwriter.VaultWriters
	Watcher       vaultwatch.Watcher
	Clock         Clock
	TextVersions  *TextVersions
	FollowSetting naming.FollowSetting
	ChunkPolicy   ChunkPolicy
	RecordLog     index.QueryLogFunc
	AbsentFiles   vaultport.AbsentFiles
	// ReportTexts receives a vault whose files of texts changed on this device. Nil tells nobody.
	ReportTexts textversion.VaultReport
}

// Locations are the files and folders the vaults of an installation are opened with.
type Locations struct {
	IndexPath, RegistryPath, ServiceDir string
}

// OpenAccess returns the readers, writers and watcher of the vaults. What the writers cannot record into the history
// goes to report.
func OpenAccess(paths Locations, timer Clock, locks *vaultwriter.Locks, watches *vaultwatch.Hub, texts *TextVersions, report func(error)) Parts {
	options := vaultconfig.Options{ServiceDir: paths.ServiceDir}
	return Parts{
		IndexPath:    paths.IndexPath,
		RegistryPath: paths.RegistryPath,
		Options:      options,
		Clock:        timer,
		TextVersions: texts,
		Readers:      vaultreader.Readers{Options: options},
		Writers:      vaultwriter.VaultWriters{Options: options, Locks: locks, ReportError: report},
		Watcher:      vaultwatch.Watcher{Options: options, Hub: watches.GetShared()},
	}
}

func OpenRegistry(path string) (vaultregistry.Ports, error) {
	list, err := openRegistry(path)
	if err != nil {
		return vaultregistry.Ports{}, err
	}
	return vaultregistry.Ports{
		Vaults: list, Lookup: list, Saver: list, Remover: list, Recorder: list, Last: list,
	}, nil
}

func openRegistry(path string) (*appstate.VaultRegistry, error) {
	if path != "" {
		return appstate.OpenAt(path), nil
	}
	return appstate.Open()
}

func CreateIdentity(options vaultconfig.Options) vaultport.VaultIdentity {
	return vaultreader.Identity{Options: options}
}

func CreateTrash(clock machineport.Clock) vault.Trash { return trash.New(clock) }

// CreateDeletion is the trash of a device that has none: a folder moved to it is deleted.
func CreateDeletion() vault.Trash { return trash.Deletion{} }

func CreateVaultUseCases(c Parts, bin vault.Trash, registry vaultregistry.Ports, db *Index) VaultUseCases {
	// Erase is Unregister and a folder that goes, so the two hold one Unregister.
	unregister := vault.NewUnregister(registry.Vaults, registry.Remover, db.Vaults().Repository())
	identity := CreateIdentity(c.Options)
	erase := vault.NewErase(identity, bin, unregister)
	return VaultUseCases{
		Change: VaultListUseCases{
			Add:        NewAddVault(identity, c.Clock, registry),
			Rename:     vault.NewRename(registry.Vaults, registry.Saver, db.Vaults().Repository()),
			Remove:     vault.NewRemove(registry.Lookup, unregister, erase),
			Unregister: unregister,
			Erase:      erase,
		},
		Tree: vault.Tree{

			Import: vault.NewImport(c.Writers, filesystem.ImportedFiles{}),
		},
	}
}

func NewAddVault(identity vaultport.VaultIdentity, clock machineport.Clock, registry vaultregistry.Ports) vault.Add {
	return vault.NewAdd(identity, registry.Vaults, registry.Lookup, registry.Saver, clock, machine.UserFolders{})
}

func GetProblems(problems check.ProblemQueries) *vault.GetProblems {
	if problems == nil {
		return vault.NewGetProblems(check.Checks{})
	}
	return vault.NewGetProblems(check.CreateStandard(problems))
}

// GetEntropy returns the random source every use case assembled here is handed: the random source of the machine.
func GetEntropy() machineport.Entropy { return entropy.System{} }
