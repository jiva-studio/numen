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

// keyFile is the key vault of the dev core: one JSON object of names and keys in one file, which stands in for the key
// store of the phone.
type keyFile struct {
	mu   sync.Mutex
	path string
}

// fileKeyVault returns the key vault over the file at path. A missing file is an empty vault.
func fileKeyVault(path string) *keyFile {
	return &keyFile{path: path}
}

func (v *keyFile) Get(name string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	keys, err := v.read()
	if err != nil {
		return "", err
	}
	return keys[name], nil
}

func (v *keyFile) Has(name string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	keys, err := v.read()
	if err != nil {
		return false
	}
	_, found := keys[name]
	return found
}

func (v *keyFile) Set(name, value string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	keys, err := v.read()
	if err != nil {
		return err
	}
	keys[name] = value
	return v.write(keys)
}

func (v *keyFile) Delete(name string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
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

func (v *keyFile) read() (map[string]string, error) {
	keys := map[string]string{}
	body, err := os.ReadFile(v.path)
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
func (v *keyFile) write(keys map[string]string) error {
	body, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	dir := filepath.Dir(v.path)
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
	if err := os.Rename(file.Name(), v.path); err != nil {
		return errors.Join(err, os.Remove(file.Name()))
	}
	return nil
}
