package domainlayer

import (
	"slices"
	"strings"

	"github.com/jiva-studio/numen/tools/checks/structure/go/load"
)

// notesDomain is the package of the note model that a domain package of the core may import.
const notesDomain = load.NotesModule + "/domain"

// catalogManifest is the library of the plugin contract that a domain package of the core may import; it
// never imports the core.
const catalogManifest = load.NumenRoot + "libs/plugin/catalog/manifest"

// catalogWhen is the condition language of the plugin catalog, which a domain package of the core may
// import as it imports the manifest; it never imports the core either.
const catalogWhen = load.NumenRoot + "libs/plugin/catalog/when"

// pathscopeLibrary is the test of whether a path stays inside its root, which a domain package of the core may
// import; it imports nothing of this repository.
const pathscopeLibrary = load.NumenRoot + "libs/shared/pathscope"

func isStandardLibrary(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

func getDomainImportRefusal(to string) string {
	switch {
	case isStandardLibrary(to):
		return getStandardImportRefusal(to)
	case to == notesDomain, to == catalogManifest, to == catalogWhen, to == pathscopeLibrary, strings.HasPrefix(to, load.Module+"domain/"):
		return ""
	case strings.HasPrefix(to, load.Module):
		return "a domain package names no layer of the core other than the domain"
	}
	return "a domain package imports the standard library, the notes domain, the manifest and the condition language of the plugin catalog, pathscope and the domain packages, and no third-party code"
}

func getCoreImportRefusal(to string) string {
	if strings.HasPrefix(to, load.Module) || to == strings.TrimSuffix(load.Module, "/") {
		return "the plugin SDK and the plugin catalog import no package of the core, a domain package included"
	}
	return ""
}

// listAllowedStandardPackages returns the standard packages a domain package may import: they compute on the values
// they are given and hold no machine access, no shared state, no reflection and no dependence on the
// operating system.
func listAllowedStandardPackages() []string {
	return []string{
		"bytes", "cmp", "context", "embed", "errors", "fmt", "hash", "image", "io", "io/fs", "iter", "maps",
		"math", "math/big", "math/bits", "net/netip", "net/url", "path", "regexp", "slices", "sort",
		"strconv", "strings", "time", "unicode", "unicode/utf16", "unicode/utf8",
		"crypto/hkdf", "crypto/hmac", "crypto/sha256", "crypto/sha512",
		"encoding/base64", "encoding/binary", "encoding/hex",
	}
}

func getStandardImportRefusal(to string) string {
	if !isStandardLibrary(to) || slices.Contains(listAllowedStandardPackages(), to) {
		return ""
	}
	return "a domain package imports the standard packages that compute on their arguments (" + strings.Join(listAllowedStandardPackages(), ", ") + "), and no package of the machine, of shared state, of reflection or of the operating system"
}
