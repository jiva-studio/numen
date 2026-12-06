package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// auditSignal is one security-relevant finding in a Go source file.
type auditSignal struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Line   int    `json:"line"`
	Detail string `json:"detail,omitempty"`
}

// fileAudit holds the security audit signals found in one Go source file.
type fileAudit struct {
	Signals []auditSignal `json:"signals"`
}

var allowedEmbedExts = map[string]bool{
	".svg":  true,
	".css":  true,
	".json": true,
	".sql":  true,
	".md":   true,
	".txt":  true,
	".html": true,
	".tmpl": true,
}

var initFSCalls = []string{
	"Create",
	"Open",
	"OpenFile",
	"ReadFile",
	"WriteFile",
	"Remove",
	"RemoveAll",
	"Mkdir",
	"MkdirAll",
	"Rename",
	"Chmod",
	"ReadDir",
}

func isExecCall(in imports, expr ast.Expr) (string, bool) {
	paths, name := in.readQualifiedName(expr)
	for _, importPath := range paths {
		switch {
		case importPath == "os/exec" && (name == "Command" || name == "CommandContext"):
			return "exec." + name, true
		case importPath == "syscall" && name == "Exec":
			return "syscall.Exec", true
		}
	}
	return "", false
}

func isRemoveAllCall(in imports, expr ast.Expr) bool {
	return in.isName(expr, "os", "RemoveAll")
}

func isInitFSCall(in imports, expr ast.Expr) (string, bool) {
	paths, name := in.readQualifiedName(expr)
	for _, importPath := range paths {
		if importPath == "os" && slices.Contains(initFSCalls, name) {
			return "os." + name, true
		}
		if importPath == "io/ioutil" && (name == "ReadFile" || name == "WriteFile" || name == "ReadDir") {
			return "ioutil." + name, true
		}
	}
	return "", false
}

func parseEmbedPatterns(comment string) []string {
	rest, ok := strings.CutPrefix(comment, "//go:embed")
	if !ok {
		return nil
	}
	if len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
		return nil
	}
	rest = strings.TrimSpace(rest)
	var patterns []string
	for len(rest) > 0 {
		if rest[0] == '"' || rest[0] == '`' {
			quote := rest[0]
			end := 1
			for end < len(rest) {
				if rest[end] == '\\' && quote == '"' && end+1 < len(rest) {
					end += 2
					continue
				}
				if rest[end] == quote {
					end++
					break
				}
				end++
			}
			raw := rest[:end]
			if unquoted, err := strconv.Unquote(raw); err == nil {
				patterns = append(patterns, unquoted)
			}
			rest = strings.TrimSpace(rest[end:])
			continue
		}
		end := strings.IndexAny(rest, " \t")
		if end == -1 {
			patterns = append(patterns, rest)
			break
		}
		patterns = append(patterns, rest[:end])
		rest = strings.TrimSpace(rest[end:])
	}
	return patterns
}

func readAudit(name string, src []byte) fileAudit {
	result := fileAudit{Signals: []auditSignal{}}
	if strings.HasSuffix(name, "_test.go") {
		return result
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil && file == nil {
		return result
	}
	in := readImports(file)

	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err == nil && importPath == "unsafe" {
			result.Signals = append(result.Signals, auditSignal{
				Kind: "unsafe",
				Name: "unsafe",
				Line: fset.Position(spec.Pos()).Line,
			})
		}
	}

	for _, group := range file.Comments {
		for _, c := range group.List {
			for _, pattern := range parseEmbedPatterns(c.Text) {
				cleaned := strings.TrimPrefix(pattern, "all:")
				ext := strings.ToLower(path.Ext(cleaned))
				if ext != "" && !allowedEmbedExts[ext] {
					result.Signals = append(result.Signals, auditSignal{
						Kind:   "binary_embed",
						Name:   "go:embed",
						Line:   fset.Position(c.Pos()).Line,
						Detail: pattern,
					})
				}
			}
		}
	}

	ast.Inspect(file, func(node ast.Node) bool {
		callExpr, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		line := fset.Position(callExpr.Pos()).Line
		if execName, ok := isExecCall(in, callExpr.Fun); ok {
			result.Signals = append(result.Signals, auditSignal{
				Kind: "exec",
				Name: execName,
				Line: line,
			})
		}
		if isRemoveAllCall(in, callExpr.Fun) {
			result.Signals = append(result.Signals, auditSignal{
				Kind: "fs_delete",
				Name: "os.RemoveAll",
				Line: line,
			})
		}
		return true
	})

	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "init" || fn.Body == nil {
			continue
		}
		inspectInitBody(fset, in, fn.Body, &result)
	}

	return result
}

func inspectInitBody(fset *token.FileSet, in imports, body *ast.BlockStmt, result *fileAudit) {
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.CallExpr:
			line := fset.Position(n.Pos()).Line
			if execName, ok := isExecCall(in, n.Fun); ok {
				result.Signals = append(result.Signals, auditSignal{
					Kind:   "init_side_effect",
					Name:   execName,
					Line:   line,
					Detail: "exec in init()",
				})
			} else if api, ok := in.findClientAPI(n.Fun, usedByCall); ok {
				result.Signals = append(result.Signals, auditSignal{
					Kind:   "init_side_effect",
					Name:   api.name,
					Line:   line,
					Detail: "network in init()",
				})
			} else if fsName, ok := isInitFSCall(in, n.Fun); ok {
				result.Signals = append(result.Signals, auditSignal{
					Kind:   "init_side_effect",
					Name:   fsName,
					Line:   line,
					Detail: "filesystem in init()",
				})
			}
		case *ast.CompositeLit:
			if api, ok := in.findClientAPI(n.Type, usedByLiteral); ok {
				result.Signals = append(result.Signals, auditSignal{
					Kind:   "init_side_effect",
					Name:   api.name,
					Line:   fset.Position(n.Pos()).Line,
					Detail: "network in init()",
				})
			}
		case *ast.SelectorExpr:
			if api, ok := in.findClientAPI(n, usedByReference); ok {
				result.Signals = append(result.Signals, auditSignal{
					Kind:   "init_side_effect",
					Name:   api.name,
					Line:   fset.Position(n.Pos()).Line,
					Detail: "network in init()",
				})
			}
		}
		return true
	})
}

func listAuditGoFiles(roots []string) ([]string, error) {
	var files []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				base := d.Name()
				if base == ".git" || base == "node_modules" || base == "vendor" {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
				files = append(files, p)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return files, nil
}
