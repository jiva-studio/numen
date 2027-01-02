package themefiles

import (
	"bytes"
	"io/fs"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

// PluginFiles is the files a plugin linked into the binary carries, rooted at its folder.
type PluginFiles = fs.FS

// LinkedFiles holds the files of the plugins linked into the binary, by plugin id. A plugin linked in has no folder,
// so the stylesheets of its themes and the texts of its help are read from these files.
type LinkedFiles struct {
	mu   sync.RWMutex
	byID map[string]PluginFiles
}

// NewLinkedFiles returns a store that holds the files of no plugin.
func NewLinkedFiles() *LinkedFiles {
	return &LinkedFiles{byID: map[string]PluginFiles{}}
}

// GetPluginFiles reports false for a plugin on disk and for one linked in without files.
func (l *LinkedFiles) GetPluginFiles(pluginID string) (PluginFiles, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	files, isHeld := l.byID[pluginID]
	return files, isHeld
}

func (l *LinkedFiles) add(manifestJSON []byte, files PluginFiles) error {
	if files == nil {
		return nil
	}
	parsed, err := manifestjson.Read(bytes.NewReader(manifestJSON))
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.byID[parsed.ID] = files
	return nil
}

// LinkedRegistrar registers a plugin linked into the binary through Register and keeps the files it carries in
// Files. S is what makes the handler of the backend of the plugin.
type LinkedRegistrar[S any] struct {
	Register func(manifestJSON []byte, serve S, files PluginFiles) error
	Files    *LinkedFiles
}

// RegisterBuiltIn registers the plugin, then keeps its files, nil for none.
func (r LinkedRegistrar[S]) RegisterBuiltIn(manifestJSON []byte, serve S, files PluginFiles) error {
	if err := r.Register(manifestJSON, serve, files); err != nil {
		return err
	}
	return r.Files.add(manifestJSON, files)
}
