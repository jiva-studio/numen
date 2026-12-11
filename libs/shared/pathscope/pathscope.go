package pathscope

import (
	"path/filepath"
	"strings"
)

// IsWithin reports whether target is root or lies below it. Both are paths of the operating system.
func IsWithin(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && !IsEscape(filepath.ToSlash(rel))
}

// IsBelow reports whether target lies strictly below root: root itself is not below root.
func IsBelow(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != "." && !IsEscape(filepath.ToSlash(rel))
}

// IsEscape reports whether a slash-separated relative path is "..", or starts with the element "..".
func IsEscape(name string) bool {
	return name == ".." || strings.HasPrefix(name, "../")
}

// IsDotElement reports whether name is "." or "..": a path element that names a folder, not an entry in it.
func IsDotElement(name string) bool {
	return name == "." || name == ".."
}

// IsBaseName reports whether name is a single path element of the operating system: non-empty, not "." or "..",
// and holding no separator or volume name.
func IsBaseName(name string) bool {
	return name != "" && !IsDotElement(name) && !strings.ContainsRune(name, filepath.Separator) && name == filepath.Base(name)
}

// IsAbsolute reports whether path is an absolute path of the operating system.
func IsAbsolute(path string) bool {
	return filepath.IsAbs(path)
}

// GetBaseName returns the last element of a path of the operating system.
func GetBaseName(path string) string {
	return filepath.Base(path)
}
