// Package pluginindex publishes and reads plugin-owned texts in the shared index.
package pluginindex

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type pluginSourceIndex interface {
	SaveName(ctx context.Context, vaultID domain.VaultID, src domain.Source, name string) error
	SaveExtraction(ctx context.Context, vaultID domain.VaultID, extraction domain.SourceChunks) error
	RemoveSources(ctx context.Context, vaultID domain.VaultID, kind domain.SourceKind, paths []string) error
	GetSourcesUnder(ctx context.Context, vaultID domain.VaultID, path string) ([]domain.FileStat, error)
	GetSourceText(ctx context.Context, vaultID domain.VaultID, path string) (source.Text, bool, error)
}

// ReadSource obtains the current source from its owner.
type ReadSource func(ctx context.Context, v domain.Vault, key source.PluginKey, generation uint64, hash string) (source.PluginText, error)

// PluginPublication describes one changed source or a removed group.
type PluginPublication struct {
	Key        source.PluginKey
	Generation uint64
	Revision   uint64
	Hash       string
	Name       string
	IsDeleted  bool
	RunID      string
}

type collectionScope struct {
	vaultID    domain.VaultID
	owner      string
	collection string
}

type collectionState struct {
	generation uint64
	recipe     string
	groups     map[string]groupState
}

type groupState struct {
	revision  uint64
	isDeleted bool
	hasName   bool
	runID     string
	sourceID  string
}

// PluginSources coordinates publications and reads against the shared source index.
type PluginSources struct {
	index  pluginSourceIndex
	reader ReadSource
	clock  machineport.Clock
	cut    func() chunking.CutNotes
	wake   func(domain.VaultID)
	mu     sync.Mutex
	next   uint64
	active map[collectionScope]collectionState
}

// NewPluginSources connects plugin publications to the installation's index.
func NewPluginSources(index pluginSourceIndex, reader ReadSource, clock machineport.Clock,
	cut func() chunking.CutNotes, wake func(domain.VaultID),
) *PluginSources {
	return &PluginSources{index: index, reader: reader, clock: clock, cut: cut, wake: wake,
		active: make(map[collectionScope]collectionState)}
}

// SetEnabled opens a collection or invalidates outstanding work and removes its sources.
func (u *PluginSources) SetEnabled(ctx context.Context, v domain.Vault, owner, collection string, enabled bool) (uint64, error) {
	path, err := source.BuildPluginPrefix(owner, collection, "")
	if err != nil {
		return 0, err
	}
	scope := collectionScope{vaultID: v.ID, owner: owner, collection: collection}
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if !enabled {
		u.active[scope] = collectionState{}
		return 0, u.removeUnder(ctx, v.ID, path)
	}
	recipe := chunking.GetTextVersionRecipe(u.cut().Sizes)
	if state := u.active[scope]; state.generation != 0 && state.recipe == recipe {
		ready, err := state.hasIndex(ctx, u.index, scope)
		if err != nil {
			return 0, err
		}
		if ready {
			return state.generation, nil
		}
	}
	u.next++
	u.active[scope] = collectionState{generation: u.next, recipe: recipe, groups: make(map[string]groupState)}
	return u.next, nil
}

func (state collectionState) hasIndex(ctx context.Context, index pluginSourceIndex, scope collectionScope) (bool, error) {
	for groupID, group := range state.groups {
		if !group.hasName || group.isDeleted {
			continue
		}
		path, err := source.BuildPluginPath(source.PluginKey{Owner: scope.owner, Collection: scope.collection,
			GroupID: groupID, SourceID: groupID})
		if err != nil {
			return false, err
		}
		_, exists, err := index.GetSourceText(ctx, scope.vaultID, path)
		return exists, err
	}
	return true, nil
}

func (u *PluginSources) removeUnder(ctx context.Context, vaultID domain.VaultID, prefix string) error {
	files, err := u.index.GetSourcesUnder(ctx, vaultID, prefix)
	if err != nil {
		return err
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		if file.Kind == domain.KindPlugin {
			paths = append(paths, file.Path)
		}
	}
	return u.index.RemoveSources(ctx, vaultID, domain.KindPlugin, paths)
}

// RemoveOwner invalidates every collection of one plugin in the selected vault.
func (u *PluginSources) RemoveOwner(ctx context.Context, v domain.Vault, owner string) error {
	prefix, err := source.BuildPluginOwnerPrefix(owner)
	if err != nil {
		return err
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	for scope := range u.active {
		if scope.vaultID == v.ID && scope.owner == owner {
			u.active[scope] = collectionState{}
		}
	}
	return u.removeUnder(ctx, v.ID, prefix)
}

// RemoveOwners removes, from every vault given, the sources of each plugin that isRemoved names.
func (u *PluginSources) RemoveOwners(ctx context.Context, vaults []domain.Vault, isRemoved func(owner string) bool) error {
	for _, v := range vaults {
		files, err := u.index.GetSourcesUnder(ctx, v.ID, "/plugin")
		if err != nil {
			return err
		}
		owners := make(map[string]bool)
		for _, file := range files {
			if key, ok := source.ParsePluginPath(file.Path); ok && isRemoved(key.Owner) {
				owners[key.Owner] = true
			}
		}
		for _, owner := range slices.Sorted(maps.Keys(owners)) {
			if err := u.RemoveOwner(ctx, v, owner); err != nil {
				return err
			}
		}
	}
	return nil
}

// Publish reads and cuts a complete source outside the write lock.
func (u *PluginSources) Publish(ctx context.Context, v domain.Vault, update PluginPublication) error {
	key := update.Key
	if key.GroupID == "" || update.Revision == 0 || update.Generation == 0 || !u.isCurrent(v.ID, update) {
		return source.ErrPluginSourceUnavailable
	}
	if update.IsDeleted {
		return removeGroup(ctx, u, v.ID, update)
	}
	path, err := source.BuildPluginPath(key)
	if err != nil {
		return err
	}
	if update.Name != "" {
		return publishName(ctx, u, v.ID, update, path)
	}
	return publishText(ctx, u, v, update, path)
}

func removeGroup(ctx context.Context, u *PluginSources, id domain.VaultID, update PluginPublication) error {
	key := update.Key
	if key.SourceID != "" || update.Name != "" || update.Hash != "" {
		return source.ErrPluginSourceUnavailable
	}
	prefix, err := source.BuildPluginPrefix(key.Owner, key.Collection, key.GroupID)
	if err != nil {
		return err
	}
	return u.commit(ctx, id, update, func() error {
		return u.removeUnder(ctx, id, prefix)
	})
}

func publishName(ctx context.Context, u *PluginSources, id domain.VaultID, update PluginPublication, path string) error {
	if update.Key.SourceID != update.Key.GroupID || !hasHash(update.Name, update.Hash) {
		return source.ErrPluginSourceUnavailable
	}
	return u.commit(ctx, id, update, func() error {
		if unchanged, err := u.isUnchanged(ctx, id, path, update.Hash, ""); unchanged || err != nil {
			return err
		}
		return u.index.SaveName(ctx, id, getSource(u.clock, path, update.Hash, update.Name), update.Name)
	})
}

func publishText(ctx context.Context, u *PluginSources, v domain.Vault, update PluginPublication, path string) error {
	key := update.Key
	if key.SourceID == key.GroupID {
		return source.ErrPluginSourceUnavailable
	}
	cut := u.cut()
	recipe := chunking.GetTextVersionRecipe(cut.Sizes)
	if unchanged, err := u.isUnchanged(ctx, v.ID, path, update.Hash, recipe); err != nil {
		return err
	} else if unchanged {
		if _, err := u.ReadPluginSource(ctx, v, path, update.Hash); err != nil {
			return err
		}
		return u.commit(ctx, v.ID, update, func() error { return u.verifySource(ctx, v.ID, path, update.Hash) })
	}
	text, err := u.read(ctx, v, key, update.Generation, update.Hash)
	if err != nil {
		return err
	}
	doc := domain.NewVersionText(domain.TextVersion{}, []domain.TextSegment{{Text: text.Text}})
	src := getSource(u.clock, path, update.Hash, text.Text)
	src.Recipe = recipe
	extraction := domain.SourceChunks{Source: src, Chunks: chunking.CutVersion(doc, cut.Sizes, cut.Legibility)}
	err = u.commit(ctx, v.ID, update, func() error {
		return u.index.SaveExtraction(ctx, v.ID, extraction)
	})
	if err == nil && u.wake != nil {
		u.wake(v.ID)
	}
	return err
}

func (u *PluginSources) isUnchanged(ctx context.Context, id domain.VaultID, path, hash, recipe string) (bool, error) {
	record, exists, err := u.index.GetSourceText(ctx, id, path)
	return exists && record.ContentHash == hash && (recipe == "" || record.Recipe == recipe), err
}

func getSource(clock machineport.Clock, path, hash, text string) domain.Source {
	return domain.Source{FileStat: domain.FileStat{Path: path, Kind: domain.KindPlugin,
		Size: int64(len(text)), ModTime: clock.Now()}, ContentHash: hash}
}

func (u *PluginSources) isCurrent(id domain.VaultID, update PluginPublication) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.canCommit(id, update)
}

func (u *PluginSources) canCommit(id domain.VaultID, update PluginPublication) bool {
	key := update.Key
	state := u.active[collectionScope{vaultID: id, owner: key.Owner, collection: key.Collection}]
	group := state.groups[key.GroupID]
	return update.Generation != 0 && state.generation == update.Generation &&
		update.Revision >= group.revision && (!group.isDeleted || update.IsDeleted)
}

func (u *PluginSources) commit(ctx context.Context, id domain.VaultID, update PluginPublication, write func() error) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if !u.canCommit(id, update) {
		return source.ErrPluginSourceUnavailable
	}
	if err := write(); err != nil {
		return fmt.Errorf("store plugin source: %w", err)
	}
	key := update.Key
	state := u.active[collectionScope{vaultID: id, owner: key.Owner, collection: key.Collection}]
	group := state.groups[key.GroupID]
	group.revision = update.Revision
	group.isDeleted = update.IsDeleted
	group.hasName = group.hasName || update.Name != ""
	if update.Name == "" {
		group.recordSource(update.RunID, key.SourceID)
	}
	state.groups[key.GroupID] = group
	return nil
}

func (g *groupState) recordSource(runID, sourceID string) {
	if runID == g.runID && sourceID != g.sourceID {
		g.sourceID = ""
		return
	}
	g.runID = runID
	g.sourceID = sourceID
}

// GetBoundary returns the path of the only source in the latest publication run. A collection that
// was turned off returns source.ErrCollectionDisabled, and a run other than the latest one of the
// group source.ErrRunUnpublished.
func (u *PluginSources) GetBoundary(id domain.VaultID, key source.PluginKey, runID string) (string, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	state, isKnown := u.active[collectionScope{vaultID: id, owner: key.Owner, collection: key.Collection}]
	if isKnown && state.generation == 0 {
		return "", source.ErrCollectionDisabled
	}
	group := state.groups[key.GroupID]
	if group.runID != runID && !group.isDeleted {
		return "", source.ErrRunUnpublished
	}
	if runID == "" || group.isDeleted || group.sourceID == "" {
		return "", source.ErrPluginSourceUnavailable
	}
	key.SourceID = group.sourceID
	return source.BuildPluginPath(key)
}

func hasHash(text, expected string) bool {
	hash := sha256.Sum256([]byte(text))
	return hex.EncodeToString(hash[:]) == expected
}
