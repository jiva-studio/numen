package pathscope_test

import (
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

func TestIsWithin(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "vault")
	tests := []struct {
		name   string
		target string
		want   bool
	}{
		{"the root itself", root, true},
		{"a file below", filepath.Join(root, "notes", "a.md"), true},
		{"a name that starts with dots", filepath.Join(root, "..x"), true},
		{"a folder that starts with dots", filepath.Join(root, "..x", "a.md"), true},
		{"the parent", filepath.Dir(root), false},
		{"a sibling", filepath.Join(filepath.Dir(root), "other"), false},
		{"a sibling that shares the prefix", root + "-copy", false},
		{"a climb out and back in", filepath.Join(root, "..", "vault", "a.md"), true},
		{"a climb out", filepath.Join(root, "..", "other"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pathscope.IsWithin(root, tt.target); got != tt.want {
				t.Errorf("IsWithin(%q, %q) = %v, want %v", root, tt.target, got, tt.want)
			}
		})
	}
}

func TestIsWithinRelativeRoot(t *testing.T) {
	if !pathscope.IsWithin("vault", filepath.Join("vault", "a.md")) {
		t.Error("a file below a relative root is not within it")
	}
	if pathscope.IsWithin("vault", filepath.Join("other", "a.md")) {
		t.Error("a file beside a relative root is within it")
	}
}

func TestIsWithinMixedRootAndTarget(t *testing.T) {
	if pathscope.IsWithin("vault", filepath.Join(string(filepath.Separator), "vault", "a.md")) {
		t.Error("an absolute target is within a relative root")
	}
}

func TestIsBelow(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "vault")
	tests := []struct {
		name   string
		target string
		want   bool
	}{
		{"the root itself", root, false},
		{"the root with a trailing climb back", filepath.Join(root, "notes", ".."), false},
		{"a file below", filepath.Join(root, "a.md"), true},
		{"a name that starts with dots", filepath.Join(root, "..x"), true},
		{"the parent", filepath.Dir(root), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pathscope.IsBelow(root, tt.target); got != tt.want {
				t.Errorf("IsBelow(%q, %q) = %v, want %v", root, tt.target, got, tt.want)
			}
		})
	}
}

func TestIsEscape(t *testing.T) {
	tests := []struct {
		name string
		path string
		want bool
	}{
		{"the parent", "..", true},
		{"a path in the parent", "../a.md", true},
		{"a deep climb", "../../a.md", true},
		{"a file below", "a/b.md", false},
		{"the same folder", ".", false},
		{"a name that starts with dots", "..x", false},
		{"a name that starts with dots below", "..x/a.md", false},
		{"dots inside a name", "a..b/c", false},
		{"a climb that is not first", "a/../b", false},
		{"empty", "", false},
		{"three dots", "...", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pathscope.IsEscape(tt.path); got != tt.want {
				t.Errorf("IsEscape(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestIsDotElement(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{".", true},
		{"..", true},
		{"...", false},
		{"..x", false},
		{".x", false},
		{"", false},
		{"a/..", false},
		{"../", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pathscope.IsDotElement(tt.name); got != tt.want {
				t.Errorf("IsDotElement(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestIsBaseName(t *testing.T) {
	sep := string(filepath.Separator)
	tests := []struct {
		label string
		name  string
		want  bool
	}{
		{"a file name", "a.md", true},
		{"a plain name", "dark", true},
		{"a dotfile", ".hidden", true},
		{"a name starting with two dots", "..x", true},
		{"three dots", "...", true},
		{"empty", "", false},
		{"current directory", ".", false},
		{"parent directory", "..", false},
		{"slash", "/", false},
		{"separator", sep, false},
		{"nested path", "a" + sep + "b", false},
		{"leading separator", sep + "a", false},
		{"trailing separator", "a" + sep, false},
	}
	for _, tt := range tests {
		t.Run(tt.label, func(t *testing.T) {
			if got := pathscope.IsBaseName(tt.name); got != tt.want {
				t.Errorf("IsBaseName(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestIsAbsolute(t *testing.T) {
	if !pathscope.IsAbsolute(filepath.Join(string(filepath.Separator), "vault")) || pathscope.IsAbsolute(filepath.Join("vault", "notes")) || pathscope.IsAbsolute("") {
		t.Error("IsAbsolute must hold for a rooted path and for no relative path")
	}
}

func TestGetBaseName(t *testing.T) {
	if got := pathscope.GetBaseName(filepath.Join(string(filepath.Separator), "vaults", "notes")); got != "notes" {
		t.Errorf("GetBaseName() = %q, want notes", got)
	}
}
