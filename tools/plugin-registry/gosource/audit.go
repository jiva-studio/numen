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

func isAllowedEmbedFile(name string) bool {
	return allowedEmbedExts[strings.ToLower(path.Ext(name))]
}

// listDisallowedEmbeds returns the parts of a //go:embed pattern that embed a file of a type not
// allowed: the pattern itself when it names a disallowed extension, or, for a pattern without an
// extension (a directory or a glob such as assets/*), every disallowed file it matches under dir.
func listDisallowedEmbeds(dir, pattern string) []string {
	cleaned := strings.TrimPrefix(pattern, "all:")
	if path.Ext(cleaned) != "" {
		if isAllowedEmbedFile(cleaned) {
			return nil
		}
		return []string{pattern}
	}
	matches, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(cleaned)))
	if err != nil {
		return []string{pattern}
	}
	var found []string
	for _, match := range matches {
		_ = filepath.WalkDir(match, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || isAllowedEmbedFile(d.Name()) {
				return nil
			}
			rel, relErr := filepath.Rel(dir, p)
			if relErr != nil {
				rel = p
			}
			found = append(found, filepath.ToSlash(rel))
			return nil
		})
	}
	return found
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
				for _, detail := range listDisallowedEmbeds(filepath.Dir(name), pattern) {
					result.Signals = append(result.Signals, auditSignal{
						Kind:   "binary_embed",
						Name:   "go:embed",
						Line:   fset.Position(c.Pos()).Line,
						Detail: detail,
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

// findInitNetworkCall reports a call that performs network I/O: a client function such as
// http.Get or websocket.Dial, or a method of a package-level client such as http.DefaultClient.
func findInitNetworkCall(in imports, call *ast.CallExpr) (string, bool) {
	if api, ok := in.findClientAPI(call.Fun, usedByCall); ok {
		return api.name, true
	}
	if api, ok := in.findClientAPI(call.Fun, usedByReference); ok {
		return api.name, true
	}
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if api, ok := in.findClientAPI(sel.X, usedByReference); ok {
			return api.name, true
		}
	}
	return "", false
}

// inspectInitBody reports the side effects of an init function. A function literal runs during
// init only when it is invoked on the spot, as in func(){...}(), go func(){...}() or
// defer func(){...}(); one that is stored or passed as a callback is not inspected.
func inspectInitBody(fset *token.FileSet, in imports, body *ast.BlockStmt, result *fileAudit) {
	invoked := map[*ast.FuncLit]bool{}
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			return invoked[n]
		case *ast.CallExpr:
			if lit, ok := ast.Unparen(n.Fun).(*ast.FuncLit); ok {
				invoked[lit] = true
			}
			line := fset.Position(n.Pos()).Line
			if execName, ok := isExecCall(in, n.Fun); ok {
				result.Signals = append(result.Signals, auditSignal{
					Kind:   "init_side_effect",
					Name:   execName,
					Line:   line,
					Detail: "exec in init()",
				})
			} else if name, ok := findInitNetworkCall(in, n); ok {
				result.Signals = append(result.Signals, auditSignal{
					Kind:   "init_side_effect",
					Name:   name,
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
