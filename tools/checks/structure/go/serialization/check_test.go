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
	nestedSource := "package add\n\n" +
		"type Config struct {\n\tTitle string `toml:\"title\"`\n\tMeta struct {\n\t\tAuthor string `json:\"author\"`\n\t}\n}\n\n" +
		"func parse() {\n\tvar inline struct {\n\t\tKey string `toml:\"key\"`\n\t}\n\t_ = inline\n}\n"
	root := load.WriteTreeFixture(t, map[string]string{
		"libs/core/kernel/domain/note/note.go":                   plantedFile("note", "encoding/json", "Note", "Title", `json:"title"`),
		"libs/core/kernel/port/store/store.go":                   plantedFile("store", "google.golang.org/protobuf/proto", "Row", "ID", `db:"id"`),
		"plugins/todos/backend/domain/todo/todo.go":              plantedFile("todo", "", "Todo", "Title", `yaml:"title"`),
		"plugins/todos/backend/ports/store/store.go":             plantedFile("store", "gopkg.in/yaml.v3", "Row", "ID", `validate:"required"`),
		"plugins/todos/backend/ports/store/sqlstore/sqlstore.go": plantedFile("sqlstore", "", "Row", "ID", `sql:"id"`),
		"plugins/todos/backend/usecase/add/add.go":               plantedFile("add", "github.com/pelletier/go-toml", "Input", "Text", `xml:"text"`),
		"plugins/todos/backend/usecase/add/nested.go":            nestedSource,
		"plugins/todos/backend/usecase/add/add_test.go":          plantedFile("add", "encoding/json", "fixture", "Name", `json:"name"`),
		"plugins/todos/backend/wire/todoswire/wire.go":           plantedFile("todoswire", "encoding/json", "Request", "Text", `json:"text"`),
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
		at("plugins/todos/backend/usecase/add/add.go") + " imports github.com/pelletier/go-toml: inner layers do not parse wire or storage formats",
		at("plugins/todos/backend/usecase/add/nested.go") + " Config.Title has serialization tag `toml:\"title\"`: format tags belong on adapter DTOs",
		at("plugins/todos/backend/usecase/add/nested.go") + " <struct>.Author has serialization tag `json:\"author\"`: format tags belong on adapter DTOs",
		at("plugins/todos/backend/usecase/add/nested.go") + " <struct>.Key has serialization tag `toml:\"key\"`: format tags belong on adapter DTOs",
	}
	slices.Sort(want)
	if !slices.Equal(wrong, want) {
		t.Errorf("the rule rejects %v, want %v", wrong, want)
	}
	if read != 7 {
		t.Errorf("%d files read, want 7", read)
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

func plantedFile(pkg, imported, typeName, field, tag string) string {
	source := "package " + pkg + "\n\n"
	if imported != "" {
		source += "import _ \"" + imported + "\"\n\n"
	}
	return source + "type " + typeName + " struct {\n\t" + field + " string `" + tag + "`\n}\n"
}
