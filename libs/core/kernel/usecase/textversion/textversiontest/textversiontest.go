// Package textversiontest builds the use cases over the text versions the way the container builds them, for
// the tests of several packages.
package textversiontest

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// TextVersions are the use cases over the text versions of vault files, built the way the container builds them:
// the three work the same stores.
type TextVersions struct {
	*textversion.Versions
	Texts   *textversion.Texts
	Changes *textversion.Changes
}

// NewTextVersions builds the use cases over the stores, the file stores, the enabled plugins, the vault
// readers and the clock.
func NewTextVersions(
	stores textversion.VersionStores, files textversion.TextFileStores, plugins textversion.TextPlugins,
	readers vaultport.VaultReaders, clock machineport.Clock,
) *TextVersions {
	texts := textversion.NewTexts(stores, files, readers, clock)
	changes := textversion.NewChanges(texts, func(domain.VaultID) {})
	versions := textversion.NewVersions(texts, plugins, clock, changes)
	return &TextVersions{Versions: versions, Texts: texts, Changes: changes}
}

// InstalledPluginID is the plugin of InstalledPlugins.
const InstalledPluginID = "org.example.garden"

// InstalledPlugins is an installation with one enabled plugin that has the capabilities, and no known plugin where it is
// nil.
type InstalledPlugins manifest.Capabilities

func (p InstalledPlugins) ListPlugins() []manifest.DiscoveredPlugin {
	if p == nil {
		return nil
	}
	return []manifest.DiscoveredPlugin{{Manifest: manifest.Manifest{ID: InstalledPluginID, Capabilities: manifest.Capabilities(p)}}}
}

func (p InstalledPlugins) IsPluginEnabled(id string) bool { return p != nil && id == InstalledPluginID }

type anyPlugin struct{}

func (anyPlugin) IsEnabled(string) bool { return true }

// NewVersionsOfAnyPlugin builds the use cases with every plugin enabled.
func NewVersionsOfAnyPlugin(
	stores textversion.VersionStores, files textversion.TextFileStores, readers vaultport.VaultReaders, clock machineport.Clock,
) *TextVersions {
	return NewTextVersions(stores, files, anyPlugin{}, readers, clock)
}

// PutText puts a text the plugin made from the content the file at the path has.
func (t *TextVersions) PutText(tb testing.TB, v domain.Vault, path, pluginID, key, words string) domain.TextVersion {
	tb.Helper()
	hash, err := t.Texts.GetContentHash(tb.Context(), v, path)
	if err != nil {
		tb.Fatal(err)
	}
	return t.put(tb, v, pluginID, plugin.TextPut{Path: path, Key: key, InputHash: hash}, words)
}

// PutPropertyText puts a text that follows the property from note to note and does not depend on the content of the note.
func (t *TextVersions) PutPropertyText(
	tb testing.TB, v domain.Vault, path string, property domain.TextSourceProperty, pluginID, words string,
) domain.TextVersion {
	tb.Helper()
	return t.put(tb, v, pluginID, plugin.TextPut{Path: path, Key: "transcript", SourceProperty: property}, words)
}

func (t *TextVersions) put(tb testing.TB, v domain.Vault, pluginID string, params plugin.TextPut, words string) domain.TextVersion {
	tb.Helper()
	params.Kind = "transcript"
	params.Segments = []domain.TextSegment{{Text: words, Selector: `{"t":[0,4]}`}}
	version, err := t.PutVersion(tb.Context(), v, pluginID, params)
	if err != nil {
		tb.Fatal(err)
	}
	return version
}
