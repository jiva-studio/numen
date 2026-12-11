package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
)

// OpenEnsureRegistered opens the list of vaults and returns the use case that has a folder on it.
func (c Config) OpenEnsureRegistered(res *Resources) (vault.EnsureRegistered, error) {
	ports, err := vaultwiring.OpenRegistry(c.RegistryPath)
	if err != nil {
		return vault.EnsureRegistered{}, err
	}
	identity := vaultwiring.CreateIdentity(vaultconfig.Options{ServiceDir: c.ServiceDir})
	add := vaultwiring.NewAddVault(identity, GetClock(res), ports)
	return vault.NewEnsureRegistered(identity, ports.Lookup, add, ports.Recorder), nil
}

func (c Config) openIndex(res *Resources, ctx context.Context) (*vaultwiring.Index, error) {
	timer := GetClock(res)
	db, err := vaultwiring.OpenIndexAt(ctx, c.IndexPath, index.WithQueryLog(timer, openOptionalRecordLog(c.IndexPath, res)))
	if err == nil && c.Absent {
		res.absentFiles = db.Vaults().AbsentFiles()
	}
	return db, err
}

func getVaultLocations(paths Paths) vaultwiring.Locations {
	return vaultwiring.Locations{IndexPath: paths.IndexPath, RegistryPath: paths.RegistryPath, ServiceDir: paths.ServiceDir}
}
