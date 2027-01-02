package pluginindex_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type publicationFixture struct {
	db        *index.DB
	vault     domain.Vault
	key       source.PluginKey
	reader    *pluginSourceReader
	sources   *pluginindex.PluginSources
	wakeCount int
}

func newPublicationFixture(t *testing.T) *publicationFixture {
	t.Helper()
	f := &publicationFixture{
		db:     openIndex(t),
		vault:  domain.Vault{ID: "writing"},
		key:    source.PluginKey{Owner: "md.numen.test", Collection: "texts", GroupID: "one", SourceID: "message"},
		reader: &pluginSourceReader{text: source.PluginText{Title: "Field notes", Text: "Wolves follow the trail", RunID: "latest"}},
	}
	if err := f.db.Vaults().Repository().Register(t.Context(), f.vault.ID); err != nil {
		t.Fatal(err)
	}
	f.sources = pluginindex.NewPluginSources(f.db.Chunks().Sources(), f.reader.Read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, func(domain.VaultID) { f.wakeCount++ })
	return f
}

func TestInvalidPublicationsPreserveTheCollection(t *testing.T) {
	t.Parallel()
	f := newPublicationFixture(t)
	ctx := t.Context()
	first := publishPluginExample(ctx, t, f.sources, f.vault, f.key, f.reader.text)
	if generation, err := f.sources.SetEnabled(ctx, f.vault, f.key.Owner, "../texts", true); generation != 0 || !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Errorf("invalid collection = %d, %v", generation, err)
	}
	if err := f.sources.RemoveOwner(ctx, f.vault, "../owner"); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Errorf("invalid owner = %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if generation, err := f.sources.SetEnabled(canceled, f.vault, f.key.Owner, f.key.Collection, false); generation != 0 || !errors.Is(err, context.Canceled) {
		t.Errorf("canceled removal = %d, %v", generation, err)
	}
	f.reader.onRead = func() { t.Error("invalid publication requested content") }
	group := f.key
	group.SourceID = ""
	name := group
	name.SourceID = group.GroupID
	invalid := f.key
	invalid.SourceID = "../message"
	empty := group
	empty.GroupID = ""
	badGroup := group
	badGroup.GroupID = "../one"
	other := f.key
	other.GroupID = "new"
	other.SourceID = "second"
	for _, c := range []struct {
		label  string
		update pluginindex.PluginPublication
	}{
		{"empty group", pluginindex.PluginPublication{Key: empty, Generation: first.Generation, Revision: 2, IsDeleted: true}},
		{"invalid group", pluginindex.PluginPublication{Key: badGroup, Generation: first.Generation, Revision: 2, IsDeleted: true}},
		{"invalid source", pluginindex.PluginPublication{Key: invalid, Generation: first.Generation, Revision: 2, Hash: first.Hash}},
		{"zero revision", pluginindex.PluginPublication{Key: other, Generation: first.Generation, Hash: first.Hash}},
		{"zero generation", pluginindex.PluginPublication{Key: other, Revision: 1, Hash: first.Hash}},
		{"delete with source", pluginindex.PluginPublication{Key: f.key, Generation: first.Generation, Revision: 2, IsDeleted: true}},
		{"delete with name", pluginindex.PluginPublication{Key: group, Generation: first.Generation, Revision: 2, IsDeleted: true, Name: "title"}},
		{"delete with hash", pluginindex.PluginPublication{Key: group, Generation: first.Generation, Revision: 2, IsDeleted: true, Hash: first.Hash}},
		{"name on text", pluginindex.PluginPublication{Key: f.key, Generation: first.Generation, Revision: 2, Name: "title", Hash: getPluginHash("title")}},
		{"name with incorrect hash", pluginindex.PluginPublication{Key: name, Generation: first.Generation, Revision: 2, Name: "title", Hash: first.Hash}},
		{"text on name", pluginindex.PluginPublication{Key: name, Generation: first.Generation, Revision: 2, Hash: first.Hash}},
	} {
		if err := f.sources.Publish(ctx, f.vault, c.update); !errors.Is(err, source.ErrPluginSourceUnavailable) {
			t.Errorf("%s = %v, want unavailable", c.label, err)
		}
	}
	files, err := f.db.Chunks().Sources().GetFileStats(ctx, f.vault.ID, domain.KindPlugin)
	if err != nil || len(files) != 2 || f.wakeCount != 1 {
		t.Fatalf("files = %v, wakes = %d, error = %v", files, f.wakeCount, err)
	}
	if err := f.sources.Publish(ctx, f.vault, first); err != nil {
		t.Errorf("original publication after invalid updates: %v", err)
	}
}

func TestPluginReadRejectsAReplacementGeneration(t *testing.T) {
	t.Parallel()
	f := newPublicationFixture(t)
	ctx := t.Context()
	first := publishPluginExample(ctx, t, f.sources, f.vault, f.key, f.reader.text)
	path, err := source.BuildPluginPath(f.key)
	if err != nil {
		t.Fatal(err)
	}
	f.reader.onRead = func() {
		f.reader.onRead = nil
		if _, err := f.sources.SetEnabled(ctx, f.vault, f.key.Owner, f.key.Collection, false); err != nil {
			t.Fatal(err)
		}
		next := publishPluginExample(ctx, t, f.sources, f.vault, f.key, f.reader.text)
		if next.Generation == first.Generation || next.Hash != first.Hash {
			t.Fatalf("replacement publication = %+v", next)
		}
	}
	if _, err := f.sources.ReadPluginSource(ctx, f.vault, path, first.Hash); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Fatalf("read across generations = %v", err)
	}
	if got, err := f.sources.ReadPluginSource(ctx, f.vault, path, first.Hash); err != nil || got != f.reader.text {
		t.Errorf("read after replacement = %+v, %v", got, err)
	}
}

func TestPluginReadRequiresAnActiveCollectionAtCompletion(t *testing.T) {
	t.Parallel()
	f := newPublicationFixture(t)
	ctx := t.Context()
	first := publishPluginExample(ctx, t, f.sources, f.vault, f.key, f.reader.text)
	path, err := source.BuildPluginPath(f.key)
	if err != nil {
		t.Fatal(err)
	}
	var sources *pluginindex.PluginSources
	var isOpening bool
	reads := 0
	read := func(_ context.Context, _ domain.Vault, key source.PluginKey, generation uint64, hash string) (source.PluginText, error) {
		reads++
		if generation != 0 || key != f.key || hash != first.Hash {
			t.Fatalf("read key = %+v, generation = %d, hash = %s", key, generation, hash)
		}
		if isOpening {
			if _, err := sources.SetEnabled(ctx, f.vault, f.key.Owner, f.key.Collection, true); err != nil {
				t.Fatal(err)
			}
		}
		return f.reader.text, nil
	}
	sources = pluginindex.NewPluginSources(f.db.Chunks().Sources(), read, testsupport.GetMachine(), func() chunking.CutNotes {
		return chunking.NewCutNotes(0)
	}, nil)
	if _, err := sources.ReadPluginSource(ctx, f.vault, path, first.Hash); !errors.Is(err, source.ErrPluginSourceUnavailable) || reads != 1 {
		t.Fatalf("inactive read = %v, owner calls = %d", err, reads)
	}
	isOpening = true
	if got, err := sources.ReadPluginSource(ctx, f.vault, path, first.Hash); err != nil || got != f.reader.text || reads != 2 {
		t.Fatalf("read during activation = %+v, %v, owner calls = %d", got, err, reads)
	}
	if _, err := sources.SetEnabled(ctx, f.vault, f.key.Owner, f.key.Collection, false); err != nil {
		t.Fatal(err)
	}
	publishPluginExample(ctx, t, f.sources, f.vault, f.key, f.reader.text)
	if _, err := sources.ReadPluginSource(ctx, f.vault, path, first.Hash); !errors.Is(err, source.ErrPluginSourceUnavailable) || reads != 2 {
		t.Errorf("disabled read = %v, owner calls = %d", err, reads)
	}
}

func TestPluginReadValidatesPathHashAndContent(t *testing.T) {
	t.Parallel()
	f := newPublicationFixture(t)
	ctx := t.Context()
	first := publishPluginExample(ctx, t, f.sources, f.vault, f.key, f.reader.text)
	path, err := source.BuildPluginPath(f.key)
	if err != nil {
		t.Fatal(err)
	}
	f.reader.onRead = func() { t.Error("invalid request reached owner") }
	for _, request := range []struct{ path, hash string }{
		{"notes.md", first.Hash}, {path, getPluginHash("different")},
	} {
		if _, err := f.sources.ReadPluginSource(ctx, f.vault, request.path, request.hash); !errors.Is(err, source.ErrPluginSourceUnavailable) {
			t.Errorf("read %+v = %v, want unavailable", request, err)
		}
	}
	unhashed := domain.Source{FileStat: domain.FileStat{Path: path, Kind: domain.KindPlugin}}
	if err := f.db.Chunks().Sources().SaveSource(ctx, f.vault.ID, unhashed); err != nil {
		t.Fatal(err)
	}
	if _, err := f.sources.ReadPluginSource(ctx, f.vault, path, ""); !errors.Is(err, source.ErrPluginSourceUnavailable) {
		t.Errorf("empty hash = %v", err)
	}
	f.reader.onRead = nil
	f.reader.text.Text = ""
	first.Hash = getPluginHash("")
	first.Revision++
	if err := f.sources.Publish(ctx, f.vault, first); !errors.Is(err, source.ErrPluginSourceUnavailable) || f.wakeCount != 1 {
		t.Errorf("empty text = %v, wakes = %d", err, f.wakeCount)
	}
}

func TestCanceledPublicationDoesNotAdvanceTheRevision(t *testing.T) {
	t.Parallel()
	f := newPublicationFixture(t)
	ctx := t.Context()
	first := publishPluginExample(ctx, t, f.sources, f.vault, f.key, f.reader.text)
	canceled, cancel := context.WithCancel(ctx)
	defer cancel()
	f.reader.text.Text = "A different passage"
	f.reader.onRead = cancel
	next := first
	next.Revision++
	next.Hash = getPluginHash(f.reader.text.Text)
	if err := f.sources.Publish(canceled, f.vault, next); !errors.Is(err, context.Canceled) {
		t.Fatalf("publication canceled by reader = %v", err)
	}
	f.reader.onRead = func() { t.Error("the original text should still be indexed") }
	if err := f.sources.Publish(ctx, f.vault, first); err != nil || f.wakeCount != 1 {
		t.Errorf("original publication = %v, wakes = %d", err, f.wakeCount)
	}
}

func TestOwnerRemovalInvalidatesOnlyMatchingCollections(t *testing.T) {
	t.Parallel()
	f := newPublicationFixture(t)
	ctx := t.Context()
	other := domain.Vault{ID: "reading"}
	if err := f.db.Vaults().Repository().Register(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	second := f.key
	second.Collection = "other"
	independent := f.key
	independent.Owner = "md.numen.other"
	for _, v := range []domain.Vault{f.vault, other} {
		for _, key := range []source.PluginKey{f.key, second, independent} {
			publishPluginExample(ctx, t, f.sources, v, key, f.reader.text)
		}
	}
	if err := f.sources.RemoveOwner(ctx, f.vault, f.key.Owner); err != nil {
		t.Fatal(err)
	}
	for _, v := range []domain.Vault{f.vault, other} {
		for _, key := range []source.PluginKey{f.key, second, independent} {
			path, err := f.sources.GetBoundary(v.ID, key, f.reader.text.RunID)
			if v.ID == f.vault.ID && key.Owner == f.key.Owner {
				if !errors.Is(err, source.ErrCollectionDisabled) || path != "" {
					t.Errorf("removed scope %s %+v: %q, %v", v.ID, key, path, err)
				}
			} else if err != nil || path == "" {
				t.Errorf("active scope %s %+v: %q, %v", v.ID, key, path, err)
			}
		}
	}
}

func TestCollectionReopensWithoutAnIndexedName(t *testing.T) {
	t.Parallel()
	f := newPublicationFixture(t)
	ctx := t.Context()
	generation, err := f.sources.SetEnabled(ctx, f.vault, f.key.Owner, f.key.Collection, true)
	if err != nil {
		t.Fatal(err)
	}
	update := pluginindex.PluginPublication{Key: f.key, Generation: generation, Revision: 1, Hash: getPluginHash(f.reader.text.Text)}
	if err := f.sources.Publish(ctx, f.vault, update); err != nil {
		t.Fatal(err)
	}
	if got, err := f.sources.SetEnabled(ctx, f.vault, f.key.Owner, f.key.Collection, true); err != nil || got != generation {
		t.Fatalf("text-only generation = %d, %v", got, err)
	}
	update.Key.SourceID = update.Key.GroupID
	update.Name, update.Hash = f.reader.text.Title, getPluginHash(f.reader.text.Title)
	if err := f.sources.Publish(ctx, f.vault, update); err != nil {
		t.Fatal(err)
	}
	update.Key.SourceID, update.Name, update.Hash = "", "", ""
	update.IsDeleted = true
	update.Revision++
	if err := f.sources.Publish(ctx, f.vault, update); err != nil {
		t.Fatal(err)
	}
	if got, err := f.sources.SetEnabled(ctx, f.vault, f.key.Owner, f.key.Collection, true); err != nil || got != generation {
		t.Errorf("generation after deletion = %d, %v", got, err)
	}
}
