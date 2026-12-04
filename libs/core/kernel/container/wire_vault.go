package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// EnsureVault has the folder at root on the list of vaults and returns its vault. A folder that is on the list is
// returned as it is; otherwise it is added under name, and it is recorded as the vault opened last when
// isRecordedOpened is set.
func (c Config) EnsureVault(res *Resources, root, name string, isRecordedOpened bool) (domain.Vault, error) {
	ports, err := vaultwiring.OpenRegistry(c.RegistryPath)
	if err != nil {
		return domain.Vault{}, err
	}
	identity := vaultwiring.CreateIdentity(vaultconfig.Options{ServiceDir: c.ServiceDir})
	add := vaultwiring.NewAddVault(identity, GetClock(res), ports)
	ensure := vault.NewEnsureRegistered(identity, ports.Lookup, add, ports.Recorder)
	return ensure.Execute(vault.EnsureRequest{Root: root, Name: name, IsRecordedOpened: isRecordedOpened})
}

func (c Config) openIndex(res *Resources, ctx context.Context) (*vaultwiring.Index, error) {
	timer := GetClock(res)
	db, err := vaultwiring.OpenIndexAt(ctx, c.IndexPath, index.WithQueryLog(timer, openOptionalRecordLog(c.IndexPath, res)))
	if err == nil && c.Absent {
		res.absentFiles = db.AbsentFiles()
	}
	return db, err
}

func getVaultLocations(paths Paths) vaultwiring.Locations {
	return vaultwiring.Locations{IndexPath: paths.IndexPath, RegistryPath: paths.RegistryPath, ServiceDir: paths.ServiceDir}
}
