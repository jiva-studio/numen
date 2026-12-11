package serialization

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
)

func isSerializationImport(path string) bool {
	for _, format := range []string{"encoding/json", "encoding/xml", "gopkg.in/yaml", "github.com/BurntSushi/toml", "github.com/pelletier/go-toml", "google.golang.org/protobuf"} {
		if path == format || strings.HasPrefix(path, format+"/") || strings.HasPrefix(path, format+".") {
			return true
		}
	}
	return false
}

func listSerializationTags() []string {
	return []string{"json:", "yaml:", "sql:", "db:", "xml:", "protobuf:", "toml:"}
}

func listLayerRoots(repo string) ([]string, error) {
	var roots []string
	for _, pattern := range []string{
		"libs/core/kernel/domain",
		"libs/core/kernel/port",
		"libs/core/kernel/usecase",
		"libs/shared/note/domain",
		"plugins/*/backend/domain",
		"plugins/*/backend/ports",
		"plugins/*/backend/usecase",
	} {
		found, err := filepath.Glob(filepath.Join(repo, pattern))
		if err != nil {
			return nil, err
		}
		roots = append(roots, found...)
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("no inner layer under %s: a rule checked against nothing", repo)
	}
	return roots, nil
}

func getImportFindings(path string, file *ast.File) []string {
	var wrong []string
	for _, imp := range file.Imports {
		to, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if isSerializationImport(to) {
			wrong = append(wrong, path+" imports "+to+": inner layers do not parse wire or storage formats")
		}
	}
	return wrong
}

func getTagFindings(path string, file *ast.File) []string {
	var wrong []string
	structNames := map[*ast.StructType]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		if spec, ok := n.(*ast.TypeSpec); ok {
			if st, ok := spec.Type.(*ast.StructType); ok {
				structNames[st] = spec.Name.Name
			}
			return true
		}
		st, ok := n.(*ast.StructType)
		if !ok || st.Fields == nil {
			return true
		}
		typeName := structNames[st]
		if typeName == "" {
			typeName = "<struct>"
		}
		for _, field := range st.Fields.List {
			if field.Tag == nil {
				continue
			}
			for _, tag := range listSerializationTags() {
				if strings.Contains(field.Tag.Value, tag) {
					fieldName := "<embedded>"
					if len(field.Names) > 0 {
						fieldName = field.Names[0].Name
					}
					wrong = append(wrong, path+" "+typeName+"."+fieldName+" has serialization tag "+field.Tag.Value+": format tags belong on adapter DTOs")
				}
			}
		}
		return true
	})
	return wrong
}

func findSerialization(roots []string) ([]string, int, error) {
	var wrong []string
	read := 0
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			read++
			wrong = append(wrong, getImportFindings(path, file)...)
			wrong = append(wrong, getTagFindings(path, file)...)
			return nil
		})
		if err != nil {
			return nil, read, err
		}
	}
	return wrong, read, nil
}
