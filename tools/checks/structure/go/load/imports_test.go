package load

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestGetImports_ReadsTheImportsOfEachGoFileOutsideNodeModules(t *testing.T) {
	root := WriteTreeFixture(t, map[string]string{
		"main.go":               "package alpha\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n",
		"empty.go":              "package alpha\n",
		"readme.txt":            "no Go code\n",
		"node_modules/bad/x.go": "package bad\nimport \"os\"\n",
	})
	imports, err := GetImports(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "main.go")
	if len(imports) != 1 || !slices.Equal(imports[path], []string{"fmt", "strings"}) {
		t.Errorf("imports %v, want only %s with fmt and strings", imports, path)
	}
}

func TestGetImports_FailsOnAMissingFolderAndOnAFileThatIsNoGo(t *testing.T) {
	root := WriteTreeFixture(t, map[string]string{
		"good.go":  "package p\nimport \"fmt\"\n",
		"z_bad.go": "not valid go",
	})
	if _, err := GetImports(root); err == nil {
		t.Error("a folder with a file that is no Go passed")
	}
	if _, err := GetImports(filepath.Join(root, "missing")); err == nil {
		t.Error("a missing folder passed")
	}
}
