package pathscope

import (
	"path/filepath"
	"strings"
)

// Within reports whether target is root or lies below it. Both are paths of the operating system.
func Within(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && !Climbs(filepath.ToSlash(rel))
}

// Below reports whether target lies strictly below root: root itself is not below root.
func Below(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != "." && !Climbs(filepath.ToSlash(rel))
}

// Climbs reports whether a slash-separated relative path is "..", or starts with the element "..".
func Climbs(name string) bool {
	return name == ".." || strings.HasPrefix(name, "../")
}
