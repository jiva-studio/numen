package pluginindex_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func openIndex(t *testing.T) *index.DB {
	t.Helper()
	db, err := index.Open(t.Context(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { testsupport.Close(t, db) })
	return db
}

type pluginSourceReader struct {
	text   source.PluginText
	onRead func()
}

func (r *pluginSourceReader) Read(context.Context, domain.Vault, source.PluginKey, uint64, string) (source.PluginText, error) {
	if r.onRead != nil {
		r.onRead()
	}
	return r.text, nil
}

func getPluginHash(text string) string {
	hash := sha256.Sum256([]byte(text))
	return hex.EncodeToString(hash[:])
}

func publishPluginExample(ctx context.Context, t *testing.T, sources *pluginindex.PluginSources, v domain.Vault, key source.PluginKey, text source.PluginText) pluginindex.PluginPublication {
	t.Helper()
	generation, err := sources.SetEnabled(ctx, v, key.Owner, key.Collection, true)
	if err != nil {
		t.Fatal(err)
	}
	name := key
	name.SourceID = name.GroupID
	if err := sources.Publish(ctx, v, pluginindex.PluginPublication{Key: name, Generation: generation, Revision: 1,
		Name: text.Title, Hash: getPluginHash(text.Title)}); err != nil {
		t.Fatal(err)
	}
	update := pluginindex.PluginPublication{Key: key, Generation: generation, Revision: 1, Hash: getPluginHash(text.Text), RunID: text.RunID}
	if err := sources.Publish(ctx, v, update); err != nil {
		t.Fatal(err)
	}
	return update
}

func TestPluginSourcesKeepGroupsAndVaultsIndependent(t *testing.T) {
	ctx := t.Context()
	db := openIndex(t)
	index := db.Chunks().Sources()
	reader := &pluginSourceReader{text: source.PluginText{Text: strings.Repeat("Wolves follow the trail. ", 10), Title: "Field notes"}}
	sources := pluginindex.NewPluginSources(index, reader.Read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	key := source.PluginKey{Owner: "md.numen.test", Collection: "texts", GroupID: "one", SourceID: "message"}
	path, err := source.BuildPluginPath(key)
	if err != nil {
		t.Fatal(err)
	}
	vault := domain.Vault{ID: "writing"}
	other := domain.Vault{ID: "reading"}
	for _, v := range []domain.Vault{vault, other} {
		if err := db.Vaults().Repository().Register(ctx, v.ID); err != nil {
			t.Fatal(err)
		}
	}
	first := publishPluginExample(ctx, t, sources, vault, key, reader.text)
	publishPluginExample(ctx, t, sources, other, key, reader.text)
	checkPluginChunks(t, db, vault, path, first.Hash)
	if reopened, err := sources.SetEnabled(ctx, vault, key.Owner, key.Collection, true); err != nil || reopened != first.Generation {
		t.Fatalf("reopened generation %d, error %v", reopened, err)
	}
	if got, err := sources.ReadPluginSource(ctx, vault, path, first.Hash); err != nil || got.Text != reader.text.Text {
		t.Fatalf("text %+v, error %v", got, err)
	}
	remove := pluginindex.PluginPublication{Key: key, Generation: first.Generation, Revision: 2, IsDeleted: true}
	remove.Key.SourceID = ""
	reader.onRead = func() {
		if err := sources.Publish(ctx, vault, remove); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sources.ReadPluginSource(ctx, vault, path, first.Hash); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("read during removal: %v", err)
	}
	reader.onRead = nil
	if err := sources.Publish(ctx, vault, first); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("late publication: %v", err)
	}
	if found, err := index.GetFileStats(ctx, vault.ID, domain.KindPlugin); err != nil || len(found) != 0 {
		t.Fatalf("remaining sources: %+v, %v", found, err)
	}
	if got, err := sources.ReadPluginSource(ctx, other, path, first.Hash); err != nil || got.Text != reader.text.Text {
		t.Fatalf("other vault: %+v, %v", got, err)
	}
	checkPluginTitle(t, sources, other, key, reader)
	if err := sources.RemoveOwner(ctx, other, key.Owner); err != nil {
		t.Fatal(err)
	}
	if found, err := index.GetFileStats(ctx, other.ID, domain.KindPlugin); err != nil || len(found) != 0 {
		t.Fatalf("owner cleanup: %+v, %v", found, err)
	}
}

func checkPluginChunks(t *testing.T, db *index.DB, v domain.Vault, path, hash string) {
	t.Helper()
	chunks, _, err := db.Chunks().Sources().GetUnembeddedChunks(t.Context(), v.ID, "model", "", 10)
	if err != nil || len(chunks) == 0 {
		t.Fatalf("pending chunks: %v, %v", chunks, err)
	}
	for _, chunk := range chunks {
		if chunk.Kind != domain.KindPlugin || chunk.Path != path || chunk.FileHash != hash {
			t.Fatalf("unexpected source for embedding: %+v", chunk)
		}
	}
}

func checkPluginTitle(t *testing.T, sources *pluginindex.PluginSources, v domain.Vault, key source.PluginKey, reader *pluginSourceReader) {
	t.Helper()
	key.SourceID = key.GroupID
	path, err := source.BuildPluginPath(key)
	if err != nil {
		t.Fatal(err)
	}
	hash := getPluginHash(reader.text.Title)
	if got, err := sources.ReadPluginSource(t.Context(), v, path, hash); err != nil || got.Title != reader.text.Title {
		t.Fatalf("name: %+v, %v", got, err)
	}
	reader.text.Title = "Changed title"
	if _, err := sources.ReadPluginSource(t.Context(), v, path, hash); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("stale title: %v", err)
	}
}

func TestARemovedGroupReturnsWithANewerRevision(t *testing.T) {
	ctx := t.Context()
	db := openIndex(t)
	reader := &pluginSourceReader{text: source.PluginText{Text: strings.Repeat("Wolves follow the trail. ", 10), Title: "Field notes"}}
	sources := pluginindex.NewPluginSources(db.Chunks().Sources(), reader.Read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	vault := domain.Vault{ID: "writing"}
	if err := db.Vaults().Repository().Register(ctx, vault.ID); err != nil {
		t.Fatal(err)
	}
	key := source.PluginKey{Owner: "md.numen.test", Collection: "texts", GroupID: "one", SourceID: "message"}
	path, err := source.BuildPluginPath(key)
	if err != nil {
		t.Fatal(err)
	}
	returned := publishPluginExample(ctx, t, sources, vault, key, reader.text)
	remove := pluginindex.PluginPublication{Key: key, Generation: returned.Generation, Revision: 2, IsDeleted: true}
	remove.Key.SourceID = ""
	if err := sources.Publish(ctx, vault, remove); err != nil {
		t.Fatal(err)
	}

	returned.Revision = remove.Revision
	if err := sources.Publish(ctx, vault, returned); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("a publication of the removed revision: %v", err)
	}
	returned.Revision++
	if err := sources.Publish(ctx, vault, returned); err != nil {
		t.Fatalf("a publication after the removal: %v", err)
	}
	checkPluginChunks(t, db, vault, path, returned.Hash)
}

func TestPluginSourcesDetectMissingRecordsAndRejectStaleWrites(t *testing.T) {
	ctx := t.Context()
	db := openIndex(t)
	v := domain.Vault{ID: "writing"}
	if err := db.Vaults().Repository().Register(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	reader := &pluginSourceReader{text: source.PluginText{Title: "Field notes", Text: "Wolves follow the trail"}}
	sources := pluginindex.NewPluginSources(db.Chunks().Sources(), reader.Read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	key := source.PluginKey{Owner: "md.numen.test", Collection: "texts", GroupID: "one", SourceID: "one"}
	generation, err := sources.SetEnabled(ctx, v, key.Owner, key.Collection, true)
	if err != nil {
		t.Fatal(err)
	}
	name := pluginindex.PluginPublication{Key: key, Generation: generation, Revision: 1, Name: reader.text.Title, Hash: getPluginHash(reader.text.Title)}
	if err := sources.Publish(ctx, v, name); err != nil {
		t.Fatal(err)
	}
	old, err := source.BuildPluginPath(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Chunks().Sources().RemoveSources(ctx, v.ID, domain.KindPlugin, []string{old}); err != nil {
		t.Fatal(err)
	}
	current, err := sources.SetEnabled(ctx, v, key.Owner, key.Collection, true)
	if err != nil || current == generation {
		t.Fatalf("unchanged generation %d, error %v", current, err)
	}
	if err := sources.Publish(ctx, v, name); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("stale name: %v", err)
	}
	name.Generation = current
	if err := sources.Publish(ctx, v, name); err != nil {
		t.Fatal(err)
	}
	key.SourceID = "message"
	update := pluginindex.PluginPublication{Key: key, Generation: current, Revision: 1, Hash: getPluginHash(reader.text.Text)}
	reader.onRead = func() {
		if _, err := sources.SetEnabled(ctx, v, key.Owner, key.Collection, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := sources.Publish(ctx, v, update); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("late source: %v", err)
	}
	if found, err := db.Chunks().Sources().GetFileStats(ctx, v.ID, domain.KindPlugin); err != nil || len(found) != 0 {
		t.Fatalf("remaining sources: %+v, %v", found, err)
	}
}

func TestPublicationBoundaryFollowsTheLatestSourceOfOneGroup(t *testing.T) {
	ctx := t.Context()
	db := openIndex(t)
	v := domain.Vault{ID: "writing"}
	if err := db.Vaults().Repository().Register(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	reader := &pluginSourceReader{text: source.PluginText{Text: "Wolves follow the trail", Title: "Field notes", RunID: "latest"}}
	sources := pluginindex.NewPluginSources(db.Chunks().Sources(), reader.Read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	key := source.PluginKey{Owner: "md.numen.test", Collection: "texts", GroupID: "one", SourceID: "first"}
	update := publishPluginExample(ctx, t, sources, v, key, reader.text)
	path, err := sources.GetBoundary(v.ID, key, "latest")
	if err != nil || path != "/plugin/md.numen.test/texts/one/first" {
		t.Fatalf("boundary %q, error %v", path, err)
	}
	if _, err := sources.GetBoundary(v.ID, key, "unknown"); !errors.Is(err, source.ErrRunUnpublished) {
		t.Fatalf("unknown run: %v", err)
	}
	update.Revision++
	if err := sources.Publish(ctx, v, update); err != nil {
		t.Fatal(err)
	}
	if got, err := sources.GetBoundary(v.ID, key, "latest"); err != nil || got != path {
		t.Fatalf("repeat publication boundary = %q, %v", got, err)
	}
	update.Key.SourceID = "second"
	update.Revision++
	if err := sources.Publish(ctx, v, update); err != nil {
		t.Fatal(err)
	}
	if _, err := sources.GetBoundary(v.ID, key, "latest"); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("ambiguous boundary: %v", err)
	}
	update.RunID = ""
	update.Revision++
	if err := sources.Publish(ctx, v, update); err != nil {
		t.Fatal(err)
	}
	if _, err := sources.GetBoundary(v.ID, key, ""); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("empty run: %v", err)
	}
	update.RunID = "new"
	update.Revision++
	if err := sources.Publish(ctx, v, update); err != nil {
		t.Fatal(err)
	}
	if got, err := sources.GetBoundary(v.ID, key, "new"); err != nil || got != "/plugin/md.numen.test/texts/one/second" {
		t.Fatalf("new run boundary = %q, %v", got, err)
	}
	update.Key.SourceID = ""
	update.IsDeleted = true
	update.Hash = ""
	update.Revision++
	if err := sources.Publish(ctx, v, update); err != nil {
		t.Fatal(err)
	}
	for _, run := range []string{"new", "unknown"} {
		if _, err := sources.GetBoundary(v.ID, key, run); !errors.Is(err, source.ErrPluginSourceUnavailable) {
			t.Errorf("deleted group, run %q: %v", run, err)
		}
	}
	if _, err := sources.SetEnabled(ctx, v, key.Owner, key.Collection, false); err != nil {
		t.Fatal(err)
	}
	if _, err := sources.GetBoundary(v.ID, key, "new"); !errors.Is(err, source.ErrCollectionDisabled) {
		t.Errorf("disabled collection: %v", err)
	}
}

type listedVaults = []domain.Vault

type installedPlugins map[string]bool

func (l installedPlugins) ListPlugins() []manifest.DiscoveredPlugin {
	var out []manifest.DiscoveredPlugin
	for id := range l {
		out = append(out, manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: id}})
	}
	return out
}

func (l installedPlugins) IsPluginEnabled(id string) bool { return l[id] }

func TestSourcesOfADisabledOrRemovedPluginLeaveEveryVault(t *testing.T) {
	db := openIndex(t)
	vaults := listedVaults{{ID: "writing"}, {ID: "reading"}}
	reader := &pluginSourceReader{text: source.PluginText{Title: "Field notes", Text: "Wolves follow the trail"}}
	sources := pluginindex.NewPluginSources(db.Chunks().Sources(), reader.Read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	for _, v := range vaults {
		if err := db.Vaults().Repository().Register(t.Context(), v.ID); err != nil {
			t.Fatal(err)
		}
		for _, owner := range []string{"md.numen.on", "md.numen.off", "md.numen.gone"} {
			key := source.PluginKey{Owner: owner, Collection: "texts", GroupID: "one", SourceID: "message"}
			publishPluginExample(t.Context(), t, sources, v, key, reader.text)
		}
	}
	removal := pluginindex.NewRemoval(func() (*pluginindex.PluginSources, []domain.Vault, error) {
		return sources, vaults, nil
	})
	installed := installedPlugins{"md.numen.on": true, "md.numen.off": false}
	removal.RemoveAbsent(t.Context(), installed, true, func(err error) { t.Fatal(err) })
	removal.RemoveAbsent(t.Context(), installedPlugins{}, false, func(err error) { t.Fatal(err) })
	checkIndexedOwners(t, db, vaults, "md.numen.gone", "md.numen.off", "md.numen.on")
	removal.RemoveAbsent(t.Context(), installed, false, func(err error) { t.Fatal(err) })
	checkIndexedOwners(t, db, vaults, "md.numen.on")
	if err := removal.RemovePluginSources(t.Context(), "md.numen.on"); err != nil {
		t.Fatal(err)
	}
	checkIndexedOwners(t, db, vaults)
}

func checkIndexedOwners(t *testing.T, db *index.DB, vaults listedVaults, want ...string) {
	t.Helper()
	for _, v := range vaults {
		files, err := db.Chunks().Sources().GetFileStats(t.Context(), v.ID, domain.KindPlugin)
		if err != nil {
			t.Fatal(err)
		}
		var owners []string
		for _, file := range files {
			key, _ := source.ParsePluginPath(file.Path)
			owners = append(owners, key.Owner)
		}
		if slices.Sort(owners); !slices.Equal(slices.Compact(owners), want) {
			t.Errorf("owners indexed in %s: %v, want %v", v.ID, owners, want)
		}
	}
}

func TestPublishingUnchangedTextDoesNotReadItFromItsOwner(t *testing.T) {
	db := openIndex(t)
	v := domain.Vault{ID: "writing"}
	if err := db.Vaults().Repository().Register(t.Context(), v.ID); err != nil {
		t.Fatal(err)
	}
	reader := &pluginSourceReader{text: source.PluginText{Title: "Field notes", Text: "Wolves follow the trail"}}
	sources := pluginindex.NewPluginSources(db.Chunks().Sources(), reader.Read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	key := source.PluginKey{Owner: "md.numen.test", Collection: "texts", GroupID: "one", SourceID: "message"}
	first := publishPluginExample(t.Context(), t, sources, v, key, reader.text)
	reader.onRead = func() { t.Error("the unchanged text was read from its owner") }
	if err := sources.Publish(t.Context(), v, first); err != nil {
		t.Fatal(err)
	}
}
