package vault

import (
	"fmt"
	"path"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func getPosixSystemFolders() []string {
	return []string{
		"/etc",
		"/var",
		"/usr",
		"/bin",
		"/sbin",
		"/lib",
		"/lib64",
		"/boot",
		"/dev",
		"/proc",
		"/sys",
		"/run",
		"/root",
		"/System",
		"/Library",
		"/Applications",
		"/private/etc",
		"/private/var",
	}
}

func getPosixUserSubtrees() []string {
	return []string{
		"/var/folders",
		"/private/var/folders",
		"/var/tmp",
		"/private/var/tmp",
		"/dev/shm",
		"/var/mobile/Containers",
		"/private/var/mobile/Containers",
	}
}

func getWindowsSystemFolders() []string {
	return []string{
		"/Windows",
		"/Program Files",
		"/Program Files (x86)",
		"/ProgramData",
	}
}

// CheckVaultPath refuses paths that name a filesystem root, an operating system
// folder, the user's home folder, or a hidden folder inside the home folder.
func CheckVaultPath(root, home string) error {
	cleanRoot := normalizeVaultPath(root)
	if isRootPath(cleanRoot) {
		return domain.NewDetailError(
			fmt.Sprintf("%s is a root folder and cannot be added as a vault", root),
			ErrInvalidPath,
		)
	}
	if err := checkHomePath(root, cleanRoot, home); err != nil {
		return err
	}
	if isSystemFolder(cleanRoot) {
		return domain.NewDetailError(
			fmt.Sprintf("%s is a system folder and cannot be added as a vault", root),
			ErrInvalidPath,
		)
	}
	return nil
}

func normalizeVaultPath(raw string) string {
	slashed := strings.ReplaceAll(raw, "\\", "/")
	if hasDrivePrefix(slashed) {
		return strings.ToUpper(slashed[:2]) + path.Clean(slashed[2:])
	}
	return path.Clean(slashed)
}

func hasDrivePrefix(s string) bool {
	return len(s) >= 3 && isASCIIAlpha(s[0]) && s[1] == ':' && s[2] == '/'
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isRootPath(clean string) bool {
	return clean == "/" || (hasDrivePrefix(clean) && clean[2:] == "/")
}

func checkHomePath(rawRoot, cleanRoot, home string) error {
	if home == "" {
		return nil
	}
	cleanHome := normalizeVaultPath(home)
	if cleanRoot == cleanHome {
		return domain.NewDetailError(
			fmt.Sprintf("%s is the home folder and cannot be added as a vault", rawRoot),
			ErrInvalidPath,
		)
	}
	if isHiddenUnderHome(cleanRoot, cleanHome) {
		return domain.NewDetailError(
			fmt.Sprintf("%s is inside a hidden folder of the home directory and cannot be added as a vault", rawRoot),
			ErrInvalidPath,
		)
	}
	return nil
}

func isHiddenUnderHome(cleanRoot, cleanHome string) bool {
	prefix := cleanHome
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	if !strings.HasPrefix(cleanRoot, prefix) {
		return false
	}
	rel := cleanRoot[len(prefix):]
	first, _, _ := strings.Cut(rel, "/")
	return strings.HasPrefix(first, ".")
}

func isSystemFolder(clean string) bool {
	if hasDrivePrefix(clean) {
		return isInAnyFolder(clean[2:], getWindowsSystemFolders())
	}
	if isBelowAnyFolder(clean, getPosixUserSubtrees()) {
		return false
	}
	return isInAnyFolder(clean, getPosixSystemFolders())
}

func isInAnyFolder(target string, folders []string) bool {
	for _, folder := range folders {
		if isSameOrBelow(target, folder) {
			return true
		}
	}
	return false
}

func isBelowAnyFolder(target string, folders []string) bool {
	for _, folder := range folders {
		if isStrictlyBelow(target, folder) {
			return true
		}
	}
	return false
}

func isSameOrBelow(target, folder string) bool {
	return strings.EqualFold(target, folder) || isStrictlyBelow(target, folder)
}

func isStrictlyBelow(target, folder string) bool {
	return strings.HasPrefix(strings.ToLower(target), strings.ToLower(folder)+"/")
}
