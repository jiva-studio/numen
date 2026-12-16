//go:build numen_debug

package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// fileKeyVault is the key vault of the dev core: one JSON object of names and keys in the file at this path, which
// stands in for the key store of the phone.
type fileKeyVault string

// keyFileLock orders the reads and writes of the key file within this process.
var keyFileLock sync.Mutex

func (v fileKeyVault) Get(name string) (string, error) {
	keyFileLock.Lock()
	defer keyFileLock.Unlock()
	keys, err := v.read()
	if err != nil {
		return "", err
	}
	return keys[name], nil
}

func (v fileKeyVault) Has(name string) bool {
	keyFileLock.Lock()
	defer keyFileLock.Unlock()
	keys, err := v.read()
	if err != nil {
		return false
	}
	_, found := keys[name]
	return found
}

func (v fileKeyVault) Set(name, value string) error {
	keyFileLock.Lock()
	defer keyFileLock.Unlock()
	keys, err := v.read()
	if err != nil {
		return err
	}
	keys[name] = value
	return v.write(keys)
}

func (v fileKeyVault) Delete(name string) error {
	keyFileLock.Lock()
	defer keyFileLock.Unlock()
	keys, err := v.read()
	if err != nil {
		return err
	}
	if _, found := keys[name]; !found {
		return nil
	}
	delete(keys, name)
	return v.write(keys)
}

func (v fileKeyVault) read() (map[string]string, error) {
	keys := map[string]string{}
	body, err := os.ReadFile(string(v))
	if errors.Is(err, fs.ErrNotExist) {
		return keys, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &keys); err != nil {
		return nil, err
	}
	return keys, nil
}

// write replaces the file whole, so a reader never sees half of it.
func (v fileKeyVault) write(keys map[string]string) error {
	body, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	dir := filepath.Dir(string(v))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".dev-keys-*")
	if err != nil {
		return err
	}
	if _, err := file.Write(body); err != nil {
		return errors.Join(err, file.Close(), os.Remove(file.Name()))
	}
	if err := file.Sync(); err != nil {
		return errors.Join(err, file.Close(), os.Remove(file.Name()))
	}
	if err := file.Close(); err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	if err := os.Rename(file.Name(), string(v)); err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	return nil
}
