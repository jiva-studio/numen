package settings

import "errors"

// lockSuffix is added to the name of a settings file to name the file its writers lock. The settings
// file itself cannot be locked, since every write renames a new file over it.
const lockSuffix = ".lock"

func withLock(lock func(path string) (func() error, error), path string, work func() error) (err error) {
	release, err := lock(path + lockSuffix)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, release()) }()
	return work()
}
