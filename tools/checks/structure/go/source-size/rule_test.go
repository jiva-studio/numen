package sourcesize

import (
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/mod/modfile"
)

// maxFileLines and maxPackageLines bound the lines of code of one file and of one package directory, and
// maxLineWidth bounds one line of a hand-written file. A file of five hundred lines is what a reader takes
// in at a sitting and what holds one use case or one adapter with its helpers; a package of three thousand
// lines is a dozen such files. A larger package is several concerns under one name, and a larger file is a
// package waiting to be cut. A line wider than two hundred characters is a table or a literal that a
// reader scrolls sideways through, and it hides lines from the count.
const (
	maxFileLines    = 500
	maxPackageLines = 3000
	maxLineWidth    = 200
)

func listModuleTrees(root string) ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		return nil, err
	}
	work, err := modfile.ParseWork("go.work", raw, nil)
	if err != nil {
		return nil, err
	}
	trees := make([]string, 0, len(work.Use))
	for _, one := range work.Use {
		trees = append(trees, filepath.ToSlash(filepath.Clean(one.Path)))
	}
	slices.Sort(trees)
	return trees, nil
}

func countCodeLines(src []byte) int {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var scan scanner.Scanner
	scan.Init(file, src, nil, 0)
	lines := map[int]bool{}
	for {
		pos, tok, literal := scan.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && literal == "\n" {
			continue
		}
		first := file.Line(pos)
		last := first
		if tok == token.STRING {
			last += strings.Count(literal, "\n")
		}
		for line := first; line <= last; line++ {
			lines[line] = true
		}
	}
	return len(lines)
}

func listWideLines(src []byte, limit int) []int {
	// A line that holds only a comment, or only one string literal (with the comma or bracket that closes it), or lies inside a raw string
	// literal, is data or prose that a reader skips: it is not listed, nor is a line of a declaration or assignment whose whole right-hand side
	// is a string literal. A call with a literal argument is code and is listed.
	var wide []int
	for i, line := range strings.Split(string(src), "\n") {
		if utf8.RuneCountInString(strings.TrimSuffix(line, "\r")) > limit {
			wide = append(wide, i+1)
		}
	}
	if len(wide) == 0 {
		return nil
	}
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var scan scanner.Scanner
	scan.Init(file, src, nil, scanner.ScanComments)
	occupants := map[int][]token.Token{}
	var items []scanned
	for {
		pos, tok, literal := scan.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && literal == "\n" {
			items = append(items, scanned{tok: tok, first: file.Line(pos), last: file.Line(pos)})
			continue
		}
		first := file.Line(pos)
		last := first
		if tok == token.STRING || tok == token.COMMENT {
			last += strings.Count(literal, "\n")
		}
		items = append(items, scanned{tok: tok, first: first, last: last})
		for line := first; line <= last; line++ {
			occupants[line] = append(occupants[line], tok)
		}
	}
	literals := listLiteralAssignmentLines(items)
	var kept []int
	for _, line := range wide {
		if !isProse(occupants[line]) && !literals[line] {
			kept = append(kept, line)
		}
	}
	return kept
}

func isProse(tokens []token.Token) bool {
	prose := 0
	for _, tok := range tokens {
		switch tok {
		case token.STRING, token.COMMENT:
			prose++
		case token.COMMA, token.RPAREN, token.RBRACE, token.SEMICOLON:
		default:
			return false
		}
	}
	return prose == 1
}

// sizeLimits are the bounds getOversizedSources enforces.
type sizeLimits struct {
	file, pkg, width int
}

func isSkippedDir(name string) bool {
	return name == "node_modules" || name == "testdata" || strings.HasPrefix(name, ".")
}

// oversizedSources is what a scan of the trees found: the sources over a limit, and how many files and directories it read.
type oversizedSources struct {
	found []string
	files int
	dirs  int
}

func getOversizedSources(root string, trees []string, limit sizeLimits) (oversizedSources, error) {
	var found []string
	var files, dirs int
	fsys := os.DirFS(root)
	for _, tree := range trees {
		perDir := map[string]int{}
		walkErr := fs.WalkDir(fsys, tree, func(rel string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if rel == tree {
					return nil
				}
				if _, statErr := fs.Stat(fsys, path.Join(rel, "go.mod")); isSkippedDir(entry.Name()) || statErr == nil {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(rel, ".go") {
				return nil
			}
			src, readErr := fs.ReadFile(fsys, rel)
			if readErr != nil {
				return readErr
			}
			header, isClaimed := getGeneratedHeader(src)
			if isClaimed && isProduced(fsys, rel, header) {
				return nil
			}
			if isClaimed {
				found = append(found, rel+":1 claims `"+header+"`, and no generator produces the file")
			}
			for _, line := range listWideLines(src, limit.width) {
				found = append(found, rel+":"+strconv.Itoa(line)+" is wider than "+strconv.Itoa(limit.width)+" characters")
			}
			if strings.HasSuffix(rel, "_test.go") {
				return nil
			}
			lines := countCodeLines(src)
			files++
			perDir[path.Dir(rel)] += lines
			if lines > limit.file {
				found = append(found, rel+" has "+strconv.Itoa(lines)+" lines of code, more than "+strconv.Itoa(limit.file))
			}
			return nil
		})
		if walkErr != nil {
			return oversizedSources{}, walkErr
		}
		for dir, lines := range perDir {
			dirs++
			if lines > limit.pkg {
				found = append(found, dir+" has "+strconv.Itoa(lines)+" lines of code in all, more than "+strconv.Itoa(limit.pkg))
			}
		}
	}
	slices.Sort(found)
	return oversizedSources{found: found, files: files, dirs: dirs}, nil
}

func listLiteralAssignmentLines(items []scanned) map[int]bool {
	// The right-hand side is one string literal or a concatenation of literals: `const A = "..."`, `x.f = "..." + "..."` or a keyed field
	// `Name: "...",` on a line of its own. Anything with a call or another operand on the right, or code beside it on the line, is not listed.
	covered := map[int]bool{}
	blocked := map[int]bool{}
	var segment []scanned
	flush := func() {
		isLiteral := isLiteralAssignment(segment)
		for _, one := range segment {
			for line := one.first; line <= one.last; line++ {
				covered[line] = covered[line] || isLiteral
				blocked[line] = blocked[line] || !isLiteral && one.tok != token.RPAREN && one.tok != token.RBRACK
			}
		}
		segment = nil
	}
	for _, one := range items {
		switch one.tok {
		case token.SEMICOLON, token.COMMA, token.LBRACE, token.RBRACE:
			flush()
		case token.COMMENT:
		default:
			segment = append(segment, one)
		}
	}
	flush()
	for line, isBlocked := range blocked {
		if isBlocked {
			delete(covered, line)
		}
	}
	return covered
}

func isLiteralAssignment(segment []scanned) bool {
	operator := slices.IndexFunc(segment, func(one scanned) bool {
		return one.tok == token.ASSIGN || one.tok == token.DEFINE || one.tok == token.COLON
	})
	if operator < 1 || operator == len(segment)-1 {
		return false
	}
	for _, one := range segment[:operator] {
		switch one.tok {
		case token.IDENT, token.PERIOD, token.CONST, token.VAR, token.MUL:
		default:
			return false
		}
	}
	for i, one := range segment[operator+1:] {
		if i%2 == 0 && one.tok != token.STRING || i%2 == 1 && one.tok != token.ADD {
			return false
		}
	}
	return segment[len(segment)-1].tok == token.STRING
}

// scanned is one token with the first and the last line it occupies.
type scanned struct {
	tok         token.Token
	first, last int
}
