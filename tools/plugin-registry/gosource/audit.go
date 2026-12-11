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

// fileAudit holds the security audit signals found in one Go source file. Inside init, a function
// literal counts only when it is invoked on the spot (func(){...}(), go or defer); a stored or
// passed callback does not. A //go:embed pattern without an extension is resolved against the
// files it matches.
type fileAudit struct {
	Signals []auditSignal `json:"signals"`
}

func getAllowedEmbedExts() map[string]bool {
	return map[string]bool{
		".svg":  true,
		".css":  true,
		".json": true,
		".sql":  true,
		".md":   true,
		".txt":  true,
		".html": true,
		".tmpl": true,
	}
}

func listInitFSCalls() []string {
	return []string{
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
		if importPath == "os" && slices.Contains(listInitFSCalls(), name) {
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
	if !ok || len(rest) == 0 || (rest[0] != ' ' && rest[0] != '\t') {
		return nil
	}
	rest = strings.TrimSpace(rest)
	var patterns []string
	for len(rest) > 0 {
		if rest[0] == '"' || rest[0] == '`' {
			var pattern string
			pattern, rest, ok = readQuotedEmbedPattern(rest)
			if ok {
				patterns = append(patterns, pattern)
			}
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

func readQuotedEmbedPattern(rest string) (pattern, next string, ok bool) {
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
	next = strings.TrimSpace(rest[end:])
	unquoted, err := strconv.Unquote(rest[:end])
	if err != nil {
		return "", next, false
	}
	return unquoted, next, true
}

func isAllowedEmbedFile(name string) bool {
	return getAllowedEmbedExts()[strings.ToLower(path.Ext(name))]
}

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
		disallowed, err := walkDisallowedEmbeds(dir, match)
		if err != nil {
			return []string{pattern}
		}
		found = append(found, disallowed...)
	}
	return found
}

func walkDisallowedEmbeds(dir, match string) ([]string, error) {
	var found []string
	err := filepath.WalkDir(match, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || isAllowedEmbedFile(d.Name()) {
			return nil
		}
		rel, relErr := filepath.Rel(dir, p)
		if relErr != nil {
			rel = p
		}
		found = append(found, filepath.ToSlash(rel))
		return nil
	})
	return found, err
}

const (
	initSideEffectKind = "init_side_effect"
	unsafeKind         = "unsafe"
)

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
	result.Signals = append(result.Signals, collectUnsafeSignals(fset, file)...)
	result.Signals = append(result.Signals, collectEmbedSignals(fset, file, filepath.Dir(name))...)
	result.Signals = append(result.Signals, collectCallSignals(fset, file, in)...)
	collectInitSignals(fset, file, in, &result)
	return result
}

func collectUnsafeSignals(fset *token.FileSet, file *ast.File) []auditSignal {
	var signals []auditSignal
	for _, spec := range file.Imports {
		importPath, err := strconv.Unquote(spec.Path.Value)
		if err == nil && importPath == unsafeKind {
			signals = append(signals, auditSignal{
				Kind: unsafeKind,
				Name: unsafeKind,
				Line: fset.Position(spec.Pos()).Line,
			})
		}
	}
	return signals
}

func collectEmbedSignals(fset *token.FileSet, file *ast.File, dir string) []auditSignal {
	var signals []auditSignal
	for _, group := range file.Comments {
		for _, c := range group.List {
			signals = append(signals, collectCommentEmbedSignals(fset, c, dir)...)
		}
	}
	return signals
}

func collectCommentEmbedSignals(fset *token.FileSet, c *ast.Comment, dir string) []auditSignal {
	var signals []auditSignal
	line := fset.Position(c.Pos()).Line
	for _, pattern := range parseEmbedPatterns(c.Text) {
		for _, detail := range listDisallowedEmbeds(dir, pattern) {
			signals = append(signals, auditSignal{
				Kind:   "binary_embed",
				Name:   "go:embed",
				Line:   line,
				Detail: detail,
			})
		}
	}
	return signals
}

func collectCallSignals(fset *token.FileSet, file *ast.File, in imports) []auditSignal {
	var signals []auditSignal
	ast.Inspect(file, func(node ast.Node) bool {
		callExpr, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		line := fset.Position(callExpr.Pos()).Line
		if execName, ok := isExecCall(in, callExpr.Fun); ok {
			signals = append(signals, auditSignal{Kind: "exec", Name: execName, Line: line})
		}
		if isRemoveAllCall(in, callExpr.Fun) {
			signals = append(signals, auditSignal{Kind: "fs_delete", Name: "os.RemoveAll", Line: line})
		}
		return true
	})
	return signals
}

func collectInitSignals(fset *token.FileSet, file *ast.File, in imports, result *fileAudit) {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "init" || fn.Body == nil {
			continue
		}
		inspectInitBody(fset, in, fn.Body, result)
	}
}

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

func classifyInitCall(in imports, call *ast.CallExpr) (name, detail string, ok bool) {
	if execName, found := isExecCall(in, call.Fun); found {
		return execName, "exec in init()", true
	}
	if netName, found := findInitNetworkCall(in, call); found {
		return netName, "network in init()", true
	}
	if fsName, found := isInitFSCall(in, call.Fun); found {
		return fsName, "filesystem in init()", true
	}
	return "", "", false
}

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
			if name, detail, ok := classifyInitCall(in, n); ok {
				result.Signals = append(result.Signals, auditSignal{
					Kind:   initSideEffectKind,
					Name:   name,
					Line:   fset.Position(n.Pos()).Line,
					Detail: detail,
				})
			}
		}
		return true
	})
}
