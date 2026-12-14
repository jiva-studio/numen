package security

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/pathscope"
)

const (
	selfExecutable = "/proc/self/exe"
	selfMountInfo  = "/proc/self/mountinfo"
)

// mountEntry is one line of /proc/self/mountinfo.
type mountEntry struct {
	id       string
	point    string
	readOnly bool
	fsType   string
}

// imageMount is the mount of the AppImage the application runs from: the
// read-only FUSE mount in a temporary directory that holds the running
// executable, as /proc/self/exe and /proc/self/mountinfo show it. A path
// is on it when the path, as written and resolved, lies under its mount point
// and on no other mount below it. Outside an AppImage its point is empty.
type imageMount struct {
	entry  mountEntry
	mounts []mountEntry
}

func readImageMount(executableLink, mountInfoPath string) imageMount {
	executable, err := filepath.EvalSymlinks(executableLink)
	if err != nil {
		return imageMount{}
	}
	table, err := os.ReadFile(mountInfoPath)
	if err != nil {
		return imageMount{}
	}
	mounts := parseMountInfo(string(table))
	entry, ok := findMount(mounts, executable)
	if !ok || !entry.readOnly || !strings.HasPrefix(entry.fsType, "fuse") || !IsSystemTempDir(entry.point) {
		return imageMount{}
	}
	return imageMount{entry: entry, mounts: mounts}
}

func (m imageMount) hasPath(path string) bool {
	if m.entry.point == "" {
		return false
	}
	clean, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return false
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return false
	}
	if !pathscope.IsWithin(m.entry.point, clean) || !pathscope.IsWithin(m.entry.point, resolved) {
		return false
	}
	owner, ok := findMount(m.mounts, resolved)
	return ok && owner.id == m.entry.id
}

func findMount(mounts []mountEntry, path string) (mountEntry, bool) {
	var found mountEntry
	ok := false
	for _, entry := range mounts {
		if pathscope.IsWithin(entry.point, path) && (!ok || len(entry.point) > len(found.point)) {
			found, ok = entry, true
		}
	}
	return found, ok
}

func parseMountInfo(table string) []mountEntry {
	var mounts []mountEntry
	for line := range strings.SplitSeq(table, "\n") {
		fields := strings.Fields(line)
		separator := -1
		for i, field := range fields {
			if field == "-" {
				separator = i
				break
			}
		}
		if separator < 6 || separator+1 >= len(fields) {
			continue
		}
		mounts = append(mounts, mountEntry{
			id:       fields[0],
			point:    unescapeMountField(fields[4]),
			readOnly: isReadOnly(fields[5]),
			fsType:   fields[separator+1],
		})
	}
	return mounts
}

func isReadOnly(options string) bool {
	for option := range strings.SplitSeq(options, ",") {
		if option == "ro" {
			return true
		}
	}
	return false
}

func unescapeMountField(field string) string {
	if !strings.Contains(field, `\`) {
		return field
	}
	var b strings.Builder
	for i := 0; i < len(field); i++ {
		if field[i] == '\\' && i+4 <= len(field) {
			if code, err := strconv.ParseUint(field[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(code))
				i += 3
				continue
			}
		}
		b.WriteByte(field[i])
	}
	return b.String()
}
