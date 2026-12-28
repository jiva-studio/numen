package toolbridge

import (
	"encoding/json"
	"sync"

	"google.golang.org/protobuf/encoding/protojson"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// ListingFiles keeps the tool listing of each plugin across processes.
type ListingFiles interface {
	ReadToolListing(pluginID string) ([]byte, bool)
	WriteToolListing(pluginID string, content []byte)
}

// ConfigRevisions names the configuration a plugin has now: the version of its code and its settings. Equal revisions
// are one configuration.
type ConfigRevisions interface {
	GetPluginConfigRevision(pluginID string) string
}

// IdentityChanges tells when the identity of the device may have changed. The listener is called while a lock of the
// identity is held, so it returns at once and calls no identity use case.
type IdentityChanges interface {
	OnChange(listener func())
}

// listingFile is the on-disk shape of the tools a plugin listed under one key.
type listingFile struct {
	Key     string          `json:"key"`
	Listing json.RawMessage `json:"listing"`
}

// toolList is the answer a plugin gave to ListTools under one key.
type toolList struct {
	key   string
	tools *v1.ListToolsResponse
}

// Listings is where the catalog keeps the tool listings and what it keys them by: the configuration revision of each
// plugin and the revision of the catalog of search functions the tool descriptions name. Every listing
// is dropped when Identity, unless it is nil, tells a change, because a plugin may list its tools by the identity.
type Listings struct {
	Configs  ConfigRevisions
	Files    ListingFiles
	Revision func() string
	Identity IdentityChanges
}

// listingCache keeps the ListTools answer of every plugin by plugin id, the revision of the plugin's configuration
// and the revision of the catalog of search functions the tool descriptions name, in memory and in files. drops
// counts the listings each plugin dropped, so a listing asked before a drop is not kept after it.
type listingCache struct {
	files       ListingFiles
	configs     ConfigRevisions
	getRevision func() string
	mu          sync.Mutex
	byPlugin    map[string]toolList
	drops       map[string]int
}

func newListingCache(inputs Listings) *listingCache {
	return &listingCache{
		files: inputs.Files, configs: inputs.Configs, getRevision: inputs.Revision, byPlugin: map[string]toolList{}, drops: map[string]int{},
	}
}

func (l *listingCache) getKey(pluginID string) (string, bool) {
	config := l.configs.GetPluginConfigRevision(pluginID)
	if config == "" {
		return "", false
	}
	return config + "+" + l.getRevision(), true
}

func (l *listingCache) get(pluginID, key string) (*v1.ListToolsResponse, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if kept, isKept := l.byPlugin[pluginID]; isKept && kept.key == key {
		return kept.tools, true
	}
	read, isRead := readListing(l.files, pluginID)
	if !isRead || read.key != key {
		return nil, false
	}
	l.byPlugin[pluginID] = read
	return read.tools, true
}

func (l *listingCache) getDrops(pluginID string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.drops[pluginID]
}

func (l *listingCache) drop(pluginID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drops[pluginID]++
	delete(l.byPlugin, pluginID)
	// The file keeps the tools under a key no configuration has, so the tools stay readable as the last listed and the
	// next listing, in this process or another, asks the plugin again.
	if read, isRead := readListing(l.files, pluginID); isRead {
		l.write(pluginID, toolList{key: "", tools: read.tools})
	}
}

func (l *listingCache) put(pluginID, key string, drops int, tools *v1.ListToolsResponse) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.drops[pluginID] != drops {
		return
	}
	l.byPlugin[pluginID] = toolList{key: key, tools: tools}
	l.write(pluginID, l.byPlugin[pluginID])
}

func (l *listingCache) write(pluginID string, kept toolList) {
	encoded, err := protojson.Marshal(kept.tools)
	if err != nil {
		return
	}
	content, err := json.Marshal(listingFile{Key: kept.key, Listing: encoded})
	if err != nil {
		return
	}
	l.files.WriteToolListing(pluginID, content)
}

func readListing(files ListingFiles, pluginID string) (toolList, bool) {
	content, isKept := files.ReadToolListing(pluginID)
	if !isKept {
		return toolList{}, false
	}
	var file listingFile
	if err := json.Unmarshal(content, &file); err != nil {
		return toolList{}, false
	}
	tools := &v1.ListToolsResponse{}
	if err := protojson.Unmarshal(file.Listing, tools); err != nil {
		return toolList{}, false
	}
	return toolList{key: file.Key, tools: tools}, true
}

// ListKeptTools returns the tools the plugin last listed, read from the files and not from the plugin,
// and nil where none are kept.
func ListKeptTools(files ListingFiles, pluginID string) []*v1.PluginTool {
	read, isRead := readListing(files, pluginID)
	if !isRead {
		return nil
	}
	return read.tools.GetTools()
}

// ListKeptItems returns the lister of the kept tools of a plugin as the items its contribution shows: each
// tool by its title, or by its name where it has no title, with its name as the detail.
func ListKeptItems(files ListingFiles) func(pluginID string) []plugindomain.ContributionItem {
	return func(pluginID string) []plugindomain.ContributionItem {
		kept := ListKeptTools(files, pluginID)
		items := make([]plugindomain.ContributionItem, 0, len(kept))
		for _, one := range kept {
			text := one.GetTitle()
			if text == "" {
				text = one.GetName()
			}
			items = append(items, plugindomain.ContributionItem{Text: text, Detail: one.GetName()})
		}
		return items
	}
}
