package cache

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

// diskStore keeps the entries of a named cache in one JSON file, so a value survives a restart of the plugin.
type diskStore[V any] struct {
	mu          sync.Mutex
	name        string
	dir         string
	isEnabled   bool
	handleError func(error)
}

func (s *diskStore[V]) isActive(isBackground bool) bool {
	if s.name == "" {
		return false
	}
	return isBackground || s.isEnabled || s.dir != ""
}

func (s *diskStore[V]) getPath() (string, error) {
	// gomutants:disable-next-line BRANCH_IF reason="isActive returns false for a cache without a name, so the callers that reach the disk have a name and this guard repeats that check"
	if s.name == "" {
		return "", errors.New("cache name is empty")
	}
	if s.dir != "" {
		return filepath.Join(s.dir, s.name+".json"), nil
	}
	dir, err := GetPluginDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, s.name+".json"), nil
}

const (
	// EnvCacheDir names the variable the host sets to the cache directory of the plugin.
	EnvCacheDir = "NUMEN_PLUGIN_CACHE_DIR"

	// EnvDataDir names the variable the host sets to the data directory of the plugin.
	EnvDataDir = "NUMEN_PLUGIN_DATA_DIR"

	// EnvSharedDir names the variable the host sets to the directory all plugins share.
	EnvSharedDir = "NUMEN_SHARED_CACHE_DIR"

	// EnvSharedDataDir names the variable the host sets to the directory all plugins share for what they cannot compute again.
	EnvSharedDataDir = "NUMEN_SHARED_DATA_DIR"
)

// GetPluginDir returns the cache directory the host granted the plugin. The host owns the directory:
// it creates it, keeps it apart from every other plugin, and removes it when the plugin is
// uninstalled or updated. What the plugin keeps there can be recomputed.
func GetPluginDir() (string, error) { return getGrantedDir(EnvCacheDir) }

// GetDataDir returns the data directory the host granted the plugin. What the plugin keeps there
// stays across updates of the plugin.
func GetDataDir() (string, error) { return getGrantedDir(EnvDataDir) }

// GetSharedDir returns the directory the host shares between all plugins for what can be computed again. Plugins write there only
// content that is named by its digest, write it to a temporary file in the same directory and rename it
// once its digest is verified, and never delete what is there: the host owns its lifetime.
func GetSharedDir() (string, error) { return getGrantedDir(EnvSharedDir) }

func getGrantedDir(name string) (string, error) {
	dir := os.Getenv(name)
	if dir == "" {
		return "", fmt.Errorf("the host granted no directory: %s is not set", name)
	}
	return dir, nil
}

// diskEntry is the stored form of an entry; its time keeps the TTL running across restarts.
type diskEntry[V any] struct {
	Value     V         `json:"value"`
	FetchedAt time.Time `json:"fetchedAt"`
}

func (s *diskStore[V]) read(key string) (entry[V], bool) {
	path, err := s.getPath()
	// gomutants:disable-next-line BRANCH_IF reason="without the return the empty path makes ReadFile fail and take the same return a few lines below"
	if err != nil {
		return entry[V]{}, false
	}
	s.mu.Lock()
	data, err := os.ReadFile(path)
	s.mu.Unlock()
	// gomutants:disable-next-line BRANCH_IF reason="without the return the empty data makes the decode below fail and take the same return"
	if err != nil {
		return entry[V]{}, false
	}
	var all map[string]diskEntry[V]
	// gomutants:disable-next-line BRANCH_IF reason="without the return the lookup below reads a map that is empty when the input is not valid JSON and gives the same zero and false"
	if json.Unmarshal(data, &all) != nil {
		return entry[V]{}, false
	}
	stored, found := all[key]
	if !found || !isPersistable(stored.Value) {
		return entry[V]{}, false
	}
	return entry[V]{value: stored.Value, fetchedAt: stored.FetchedAt}, true
}

func (s *diskStore[V]) write(key string, one entry[V]) {
	if !isPersistable(one.value) {
		return
	}
	if err := s.store(key, one); err != nil {
		s.reportError(fmt.Errorf("write cache entry %q: %w", key, err))
	}
}

func (s *diskStore[V]) store(key string, one entry[V]) error {
	path, err := s.getPath()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	all := make(map[string]diskEntry[V])
	if existing, readErr := os.ReadFile(path); readErr == nil {
		if unmarshalErr := json.Unmarshal(existing, &all); unmarshalErr != nil {
			s.reportError(fmt.Errorf("read cache file %s: %w", path, unmarshalErr))
			all = make(map[string]diskEntry[V])
		}
	}
	all[key] = diskEntry[V]{Value: one.value, FetchedAt: one.fetchedAt}
	data, err := json.Marshal(all)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return atomicfile.WriteFile(path, bytes.NewReader(data), 0o600)
}

func isPersistable[V any](val V) bool {
	rv := reflect.ValueOf(val)
	if !rv.IsValid() {
		return false
	}
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map {
		return rv.Len() > 0
	}
	return !rv.IsZero()
}

func (s *diskStore[V]) reportError(err error) {
	if s.handleError != nil {
		s.handleError(err)
	}
}
