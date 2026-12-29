// Package vaultdata names the files of the service folder of a vault that are a part of the vault.
package vaultdata

import (
	"path"
	"strings"
	"unicode"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Entry is one declared set of files of a vault. Owner is the plugin that declares it, empty for the core. Mask is a
// mask over names in the service folder of the vault, with wildcards in the last element only. Title and Description
// are keys of the locale files of the owner. Locales holds those files of a plugin, by language.
type Entry struct {
	Owner       string
	ID          string
	Title       string
	Description string
	Mask        string
	Locales     map[string]string
}

// GetFolder returns the folder of the service folder the files of the entry are in.
func (e Entry) GetFolder() string { return path.Dir(e.Mask) }

// IsNaming reports whether the entry names the file at name. A name that is not clean, or whose last element is
// hidden, has an upper case letter or is not valid on Windows, is named by no entry.
func (e Entry) IsNaming(name string) bool {
	folder, file := path.Split(name)
	if path.Clean(name) != name || path.Clean(folder) != e.GetFolder() || !isFileName(file) {
		return false
	}
	ok, err := path.Match(path.Base(e.Mask), file)
	return err == nil && ok
}

func isFileName(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && !strings.HasSuffix(name, ".") && !strings.HasSuffix(name, " ") &&
		name == strings.ToLower(name) && !strings.ContainsAny(name, `\:"<>|*?`) && strings.IndexFunc(name, unicode.IsControl) < 0
}

// ListEntries returns the entries of the core, then those of the installed plugins. An entry of the core outside a
// folder of its own, or in the folder of a plugin, whose name holds a dot, is left out.
func ListEntries(core manifest.VaultDataList, plugins []manifest.DiscoveredPlugin) []Entry {
	var entries []Entry
	for _, one := range core {
		area, _, isInFolder := strings.Cut(one.Files, "/")
		if !isInFolder || strings.Contains(area, ".") {
			continue
		}
		entries = append(entries, Entry{ID: one.ID, Title: one.Title, Description: one.Description, Mask: one.Files})
	}
	for _, plugin := range plugins {
		id := plugin.Manifest.ID
		for _, one := range plugin.Manifest.VaultData {
			entries = append(entries, Entry{
				Owner: id, ID: one.ID, Title: one.Title, Description: one.Description, Mask: id + "/" + one.Files, Locales: plugin.Locales,
			})
		}
	}
	return entries
}
