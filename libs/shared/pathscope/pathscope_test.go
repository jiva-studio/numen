package pathscope_test

import (
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

func TestWithin(t *testing.T) {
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
			if got := pathscope.Within(root, tt.target); got != tt.want {
				t.Errorf("Within(%q, %q) = %v, want %v", root, tt.target, got, tt.want)
			}
		})
	}
}

func TestWithinRelativeRoot(t *testing.T) {
	if !pathscope.Within("vault", filepath.Join("vault", "a.md")) {
		t.Error("a file below a relative root is not within it")
	}
	if pathscope.Within("vault", filepath.Join("other", "a.md")) {
		t.Error("a file beside a relative root is within it")
	}
}

func TestWithinMixedRootAndTarget(t *testing.T) {
	if pathscope.Within("vault", filepath.Join(string(filepath.Separator), "vault", "a.md")) {
		t.Error("an absolute target is within a relative root")
	}
}

func TestBelow(t *testing.T) {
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
			if got := pathscope.Below(root, tt.target); got != tt.want {
				t.Errorf("Below(%q, %q) = %v, want %v", root, tt.target, got, tt.want)
			}
		})
	}
}

func TestClimbs(t *testing.T) {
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
			if got := pathscope.Climbs(tt.path); got != tt.want {
				t.Errorf("Climbs(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}
