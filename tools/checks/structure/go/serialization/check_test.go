// Package serialization is the check `go/serialization`, run on the tree with the planted violations that prove it.
package serialization

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// TestNoInnerLayerImportsSerializationOrUsesFormatTags verifies that the port, usecase and domain folders of the
// kernel, the domain of the note library and the domain, ports and usecase folders of every plugin backend import no
// wire or storage format package and carry no serialization struct tags.
func TestNoInnerLayerImportsSerializationOrUsesFormatTags(t *testing.T) {
	roots, err := listLayerRoots("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	wrong, read, err := findSerialization(roots)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range wrong {
		t.Error(one)
	}
	if read == 0 {
		t.Fatal("no file of an inner layer read: the rule is checked against nothing")
	}
}

// The rule reads the folders of the inner layers it lists under a repository root and rejects a format import,
// a protobuf subpackage and a yaml version included, and a format tag in a core domain, a plugin domain, a plugin port
// and a plugin use case; it passes a tag of another kind, a test file and a plugin adapter.
func TestSerializationRule_RejectsFormatImportsAndTagsInCoreAndPluginLayers(t *testing.T) {
	root := load.WriteTreeFixture(t, map[string]string{
		"libs/core/kernel/domain/note/note.go":                   "package note\n\nimport _ \"encoding/json\"\n\ntype Note struct {\n\tTitle string `json:\"title\"`\n\tBody  string `validate:\"required\"`\n}\n",
		"libs/core/kernel/port/store/store.go":                   "package store\n\nimport _ \"google.golang.org/protobuf/proto\"\n\ntype Row struct {\n\tID string `db:\"id\"`\n}\n",
		"plugins/todos/backend/domain/todo/todo.go":              "package todo\n\ntype Todo struct {\n\tTitle string `yaml:\"title\"`\n}\n",
		"plugins/todos/backend/ports/store/store.go":             "package store\n\nimport _ \"gopkg.in/yaml.v3\"\n",
		"plugins/todos/backend/usecase/add/add.go":               "package add\n\nimport _ \"github.com/BurntSushi/toml\"\n\ntype Input struct {\n\tText string `xml:\"text\"`\n}\n",
		"plugins/todos/backend/usecase/add/add_test.go":          "package add\n\nimport _ \"encoding/json\"\n\ntype fixture struct {\n\tName string `json:\"name\"`\n}\n",
		"plugins/todos/backend/wire/todoswire/wire.go":           "package todoswire\n\nimport _ \"encoding/json\"\n\ntype Request struct {\n\tText string `json:\"text\"`\n}\n",
		"plugins/todos/backend/ports/store/sqlstore/sqlstore.go": "package sqlstore\n\ntype Row struct {\n\tID string `sql:\"id\"`\n}\n",
	})
	roots, err := listLayerRoots(root)
	if err != nil {
		t.Fatal(err)
	}
	wrong, read, err := findSerialization(roots)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(wrong)
	at := func(rel string) string { return filepath.Join(root, filepath.FromSlash(rel)) }
	want := []string{
		at("libs/core/kernel/domain/note/note.go") + " Note.Title has serialization tag `json:\"title\"`: format tags belong on adapter DTOs",
		at("libs/core/kernel/domain/note/note.go") + " imports encoding/json: inner layers do not parse wire or storage formats",
		at("libs/core/kernel/port/store/store.go") + " Row.ID has serialization tag `db:\"id\"`: format tags belong on adapter DTOs",
		at("libs/core/kernel/port/store/store.go") + " imports google.golang.org/protobuf/proto: inner layers do not parse wire or storage formats",
		at("plugins/todos/backend/domain/todo/todo.go") + " Todo.Title has serialization tag `yaml:\"title\"`: format tags belong on adapter DTOs",
		at("plugins/todos/backend/ports/store/sqlstore/sqlstore.go") + " Row.ID has serialization tag `sql:\"id\"`: format tags belong on adapter DTOs",
		at("plugins/todos/backend/ports/store/store.go") + " imports gopkg.in/yaml.v3: inner layers do not parse wire or storage formats",
		at("plugins/todos/backend/usecase/add/add.go") + " Input.Text has serialization tag `xml:\"text\"`: format tags belong on adapter DTOs",
		at("plugins/todos/backend/usecase/add/add.go") + " imports github.com/BurntSushi/toml: inner layers do not parse wire or storage formats",
	}
	slices.Sort(want)
	if !slices.Equal(wrong, want) {
		t.Errorf("the rule rejects %v, want %v", wrong, want)
	}
	if read != 6 {
		t.Errorf("%d files read, want 6", read)
	}
}

// A tree without an inner layer fails, so a rule checked against nothing does not pass.
func TestSerializationRule_FailsWithoutAnInnerLayer(t *testing.T) {
	root := load.WriteTreeFixture(t, map[string]string{"plugins/todos/backend/wire/wire.go": "package wire\n"})
	if _, err := listLayerRoots(root); err == nil {
		t.Error("a tree without an inner layer passes")
	}
}

func TestMain(m *testing.M) {
	os.Exit(load.RunTests(m))
}
