package vaultconfig

import (
	"fmt"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"strings"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

// GetContainedPath converts a path relative to a vault root into a path on this
// machine and rejects one that leaves the root.
// The check runs on the cleaned path: `notes/../../etc` starts with neither a
// slash nor a dot-dot yet escapes the root. Every outside access to a vault
// passes through here first.
func GetContainedPath(root, path, serviceDir string) (string, error) {
	target, _, err := resolveVaultPath(root, path, serviceDir)
	return target, err
}

// ResolveLinks is where the bytes of a note are: the path with every link on the
// way to it resolved. A write renames over this one, and a note kept as a link
// to another file in the vault is a link afterwards.
func ResolveLinks(root, path, serviceDir string) (string, error) {
	_, resolved, err := resolveVaultPath(root, path, serviceDir)
	return resolved, err
}

func resolveVaultPath(root, path, serviceDir string) (target, resolved string, err error) {
	clean, err := CleanPath(path)
	if err != nil {
		return "", "", err
	}
	if isOurs(clean, serviceDir) {
		return "", "", fmt.Errorf("%s belongs to the application, not to the vault", path)
	}
	contained, err := resolveContainedPath(root, clean)
	if err != nil {
		return "", "", err
	}
	if isOurs(contained.landed, serviceDir) {
		return "", "", fmt.Errorf("%s belongs to the application, not to the vault", path)
	}
	return contained.target, contained.resolved, nil
}

func isOurs(clean, serviceDir string) bool {
	if len(clean) < len(serviceDir) || !strings.EqualFold(clean[:len(serviceDir)], serviceDir) {
		return false
	}
	return len(clean) == len(serviceDir) || clean[len(serviceDir)] == '/'
}

// CleanPath returns a path a vault could hold, in the canonical form the rules use.
// It never accesses the filesystem.
func CleanPath(path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%w: it is empty", vaultdomain.ErrOutside)
	}
	// filepath.IsLocal rejects a path that is absolute or that climbs out, and on
	// Windows one that is rooted, drive-relative, or names a reserved device.
	if !filepath.IsLocal(path) || strings.ContainsRune(path, 0) {
		return "", fmt.Errorf("%s: %w", path, vaultdomain.ErrOutside)
	}
	clean := pathpkg.Clean(filepath.ToSlash(path))
	if clean == "." || (runtime.GOOS == "windows" && hasReservedDeviceName(clean)) {
		return "", fmt.Errorf("%s: %w", path, vaultdomain.ErrOutside)
	}
	return clean, nil
}

func hasReservedDeviceName(clean string) bool {
	for element := range strings.SplitSeq(clean, "/") {
		name := strings.TrimRight(element, " .")
		if dot := strings.IndexByte(name, '.'); dot >= 0 {
			name = strings.TrimRight(name[:dot], " ")
		}
		switch strings.ToUpper(name) {
		case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
			return true
		}
		if len(name) == 4 && name[3] >= '1' && name[3] <= '9' && (strings.EqualFold(name[:3], "COM") || strings.EqualFold(name[:3], "LPT")) {
			return true
		}
	}
	return false
}

// containedPath is a path inside a vault: where it points, where it ends after its links are followed, and
// the part of it under the root of the vault.
type containedPath struct {
	target, resolved, landed string
}

func resolveContainedPath(root, clean string) (containedPath, error) {
	target := filepath.Join(root, filepath.FromSlash(clean))

	// A folder inside the vault may be a link to another location, such as a synced or
	// shared folder, and a rename or write through it lands outside the vault. The
	// path text cannot show this; only the filesystem can, so the deepest existing
	// part of the path is resolved.
	resolved, err := GetDeepestExisting(target)
	if err != nil {
		return containedPath{}, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return containedPath{}, err
	}
	if !pathscope.IsWithin(root, resolved) {
		return containedPath{}, fmt.Errorf("%s: %w", clean, vaultdomain.ErrOutside)
	}
	return containedPath{target: target, resolved: resolved, landed: getRootRelativeName(resolved, root)}, nil
}

func getRootRelativeName(resolved, root string) string {
	if len(resolved) <= len(root) {
		return ""
	}
	return filepath.ToSlash(resolved[len(root)+1:])
}

// GetDeepestExisting resolves as much of a path as exists, so a file about to be
// created is judged by the folder it will land in.
func GetDeepestExisting(target string) (string, error) {
	pos := target
	var missing []string
	for {
		resolved, err := filepath.EvalSymlinks(pos)
		if err == nil {
			return filepath.Join(append([]string{resolved}, missing...)...), nil
		}
		parent := filepath.Dir(pos)
		if parent == pos {
			return "", err
		}
		missing = append([]string{filepath.Base(pos)}, missing...)
		pos = parent
	}
}
