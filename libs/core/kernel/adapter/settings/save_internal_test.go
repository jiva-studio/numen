package settings

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
)

func TestIsFieldCovered_MatchesFieldAndParentSections(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		path  []string
		field string
		want  bool
	}{
		{[]string{"app", "appearance"}, "app.appearance", true},
		{[]string{"app", "appearance"}, "app.appearance.theme", true},
		{[]string{"app", "appear"}, "app.appearance.theme", false},
	} {
		if got := isFieldCovered(one.path, one.field); got != one.want {
			t.Errorf("isFieldCovered(%v, %s) = %v", one.path, one.field, got)
		}
	}
}

func TestReplaceRange_IgnoresInvalidRange(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		from, to int
		want     string
	}{
		{-1, 2, "abcdef"},
		{4, 2, "abcdef"},
		{2, 10, "abcdef"},
		{1, 4, "aXYef"},
	} {
		if got := string(replaceRange([]byte("abcdef"), one.from, one.to, []byte("XY"))); got != one.want {
			t.Errorf("replaceRange(%d, %d) = %q, want %q", one.from, one.to, got, one.want)
		}
	}
}

func TestGetIndent_ReturnsLeadingSpaceOfLine(t *testing.T) {
	t.Parallel()
	for object, want := range map[string]string{`{"a": 1}`: "", "{\n  \t\"a\": 1\n}": "  \t"} {
		if got := getIndent([]byte(object), strings.Index(object, "1")); got != want {
			t.Errorf("getIndent(%q) = %q, want %q", object, got, want)
		}
	}
}

func TestApplySetting_AppendsSectionToOneLineFile(t *testing.T) {
	t.Parallel()
	got, err := applySetting([]byte(`{"a": 1}`), Setting{At: []string{"b", "c"}, Written: true})

	if want := `{"a": 1, "b": {"c": true}}`; err != nil || string(got) != want {
		t.Errorf("applySetting = %q, %v, want %q", got, err, want)
	}
}

func TestNilFiles_HasDefaultsAndRefusesSave(t *testing.T) {
	t.Parallel()
	var files *Files
	files.setLogLevel(logs.LevelError)

	if files.GetLogLevel() != logs.DefaultLevel || files.GetVersion() != 0 {
		t.Errorf("log level %v, version %d, want the defaults", files.GetLogLevel(), files.GetVersion())
	}
	if err := files.Save(filepath.Join(t.TempDir(), "s.json"), nil); !errors.Is(err, ErrNoFiles) {
		t.Errorf("Save = %v, want ErrNoFiles", err)
	}
}

func TestFiles_LogLevelOutsideRangeIsDefault(t *testing.T) {
	t.Parallel()
	files := NewFiles()
	if got := files.GetLogLevel(); got != logs.DefaultLevel {
		t.Errorf("the level before any is set is %v, want %v", got, logs.DefaultLevel)
	}
	for _, one := range []struct{ set, want logs.Level }{
		{logs.LevelDebug, logs.LevelDebug},
		{logs.Level(999), logs.DefaultLevel},
	} {
		files.setLogLevel(one.set)
		if got := files.GetLogLevel(); got != one.want {
			t.Errorf("level %v is read back as %v, want %v", one.set, got, one.want)
		}
	}
}

func TestIsUnwritable_MatchesPermissionAndReadOnlyFileSystem(t *testing.T) {
	t.Parallel()
	if !isUnwritable(fs.ErrPermission) || !isUnwritable(syscall.EROFS) || isUnwritable(fs.ErrNotExist) {
		t.Error("isUnwritable must hold for a denied permission and a read-only file system alone")
	}
}

func TestResolvePath_FollowsRelativeLink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file, link := filepath.Join(dir, "real.json"), filepath.Join(dir, "link.json")
	if err := os.WriteFile(file, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.json", link); err != nil {
		t.Fatal(err)
	}

	if got, want := resolvePath(link), resolvePath(file); got != want {
		t.Errorf("resolvePath(link) = %q, want %q", got, want)
	}
}
