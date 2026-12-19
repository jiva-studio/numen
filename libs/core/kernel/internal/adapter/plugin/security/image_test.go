package security

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// appImageMachine lays out, in a temporary directory, what a machine running
// an AppImage shows: the image's mount with the executable and a plugin in
// it, the mount of a second AppImage, and the table of mounts that lists them.
type appImageMachine struct {
	temp       string
	image      string
	other      string
	executable string
	link       string
	mountInfo  string
}

func createAppImageMachine(t *testing.T) appImageMachine {
	t.Helper()
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := appImageMachine{
		temp:      temp,
		image:     filepath.Join(temp, ".mount_numenAb12"),
		other:     filepath.Join(temp, ".mount_otherCd34"),
		link:      filepath.Join(temp, "exe"),
		mountInfo: filepath.Join(temp, "mountinfo"),
	}
	m.executable = filepath.Join(m.image, "usr", "bin", "numen")
	writeExecutable(t, m.executable)
	writeExecutable(t, filepath.Join(m.image, "usr", "bin", "plugins", "ocr", "bin", "ocr"))
	writeExecutable(t, filepath.Join(m.other, "usr", "bin", "plugins", "ocr", "bin", "ocr"))
	writeExecutable(t, filepath.Join(temp, "plain", "ocr", "bin", "ocr"))
	if err := os.Symlink(m.executable, m.link); err != nil {
		t.Fatal(err)
	}
	m.writeMounts(t, "ro")
	return m
}

func (m appImageMachine) writeMounts(t *testing.T, imageOptions string, extra ...string) {
	t.Helper()
	lines := []string{
		"22 1 8:1 / / rw,relatime shared:1 - ext4 /dev/sda1 rw",
		"30 22 0:30 / " + escapeMountField(m.temp) + " rw,nosuid shared:5 - tmpfs tmpfs rw",
		"41 30 0:41 / " + escapeMountField(m.image) + " " + imageOptions + ",nosuid,nodev shared:9 - fuse.numen.AppImage numen.AppImage " + imageOptions,
		"42 30 0:42 / " + escapeMountField(m.other) + " ro,nosuid,nodev shared:10 - fuse.other.AppImage other.AppImage ro",
	}
	lines = append(lines, extra...)
	if err := os.WriteFile(m.mountInfo, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func escapeMountField(path string) string {
	// The kernel writes a space, a tab, a line break and a backslash of a mount point as octal codes. A
	// temporary folder on Windows holds a backslash followed by digits, as in `\001`, which reads back as a
	// code when written plainly.
	return strings.NewReplacer(`\`, `\134`, " ", `\040`, "\t", `\011`, "\n", `\012`).Replace(path)
}

func (m appImageMachine) readImage() imageMount {
	return readImageMount(m.link, m.mountInfo)
}

func writeExecutable(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestValidateExecutablePathInAppImage(t *testing.T) {
	t.Run("a plugin inside the mount of the running AppImage is allowed", func(t *testing.T) {
		m := createAppImageMachine(t)
		pluginDir := filepath.Join(m.image, "usr", "bin", "plugins", "ocr")
		got, err := validateExecutablePath(pluginDir, "bin/ocr", m.readImage())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if want := filepath.Join(pluginDir, "bin", "ocr"); got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
		if isProhibited(pluginDir, m.readImage()) {
			t.Fatalf("expected the plugin directory %s to be allowed as a working directory", pluginDir)
		}
	})

	t.Run("a plugin inside the mount of another AppImage is refused", func(t *testing.T) {
		m := createAppImageMachine(t)
		pluginDir := filepath.Join(m.other, "usr", "bin", "plugins", "ocr")
		_, err := validateExecutablePath(pluginDir, "bin/ocr", m.readImage())
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected ErrProhibitedTempDir, got %v", err)
		}
	})

	t.Run("a plugin elsewhere in the temporary directory is refused", func(t *testing.T) {
		m := createAppImageMachine(t)
		_, err := validateExecutablePath(filepath.Join(m.temp, "plain", "ocr"), "bin/ocr", m.readImage())
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected ErrProhibitedTempDir, got %v", err)
		}
	})

	t.Run("a plugin directory in the image that links out of it is refused", func(t *testing.T) {
		m := createAppImageMachine(t)
		linked := filepath.Join(m.image, "usr", "bin", "plugins", "linked")
		if err := os.Symlink(filepath.Join(m.temp, "plain", "ocr"), linked); err != nil {
			t.Fatal(err)
		}
		_, err := validateExecutablePath(linked, "bin/ocr", m.readImage())
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected ErrProhibitedTempDir, got %v", err)
		}
		if !isProhibited(linked, m.readImage()) {
			t.Fatalf("expected the linked directory %s to be refused as a working directory", linked)
		}
	})

	t.Run("a link outside the image into it is refused", func(t *testing.T) {
		m := createAppImageMachine(t)
		linked := filepath.Join(m.temp, "into-image")
		if err := os.Symlink(filepath.Join(m.image, "usr", "bin", "plugins", "ocr"), linked); err != nil {
			t.Fatal(err)
		}
		_, err := validateExecutablePath(linked, "bin/ocr", m.readImage())
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected ErrProhibitedTempDir, got %v", err)
		}
	})

	t.Run("a writable mount of the running executable is refused", func(t *testing.T) {
		m := createAppImageMachine(t)
		m.writeMounts(t, "rw")
		_, err := validateExecutablePath(filepath.Join(m.image, "usr", "bin", "plugins", "ocr"), "bin/ocr", m.readImage())
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected ErrProhibitedTempDir, got %v", err)
		}
	})

	t.Run("a mount below the image is refused", func(t *testing.T) {
		m := createAppImageMachine(t)
		nested := filepath.Join(m.image, "usr", "bin", "plugins")
		m.writeMounts(t, "ro", "50 41 0:50 / "+escapeMountField(nested)+" rw - tmpfs tmpfs rw")
		_, err := validateExecutablePath(filepath.Join(nested, "ocr"), "bin/ocr", m.readImage())
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected ErrProhibitedTempDir, got %v", err)
		}
	})

	t.Run("an executable outside any image allows no temporary path", func(t *testing.T) {
		m := createAppImageMachine(t)
		outside := filepath.Join(m.temp, "plain", "numen")
		writeExecutable(t, outside)
		if err := os.Remove(m.link); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, m.link); err != nil {
			t.Fatal(err)
		}
		_, err := validateExecutablePath(filepath.Join(m.image, "usr", "bin", "plugins", "ocr"), "bin/ocr", m.readImage())
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected ErrProhibitedTempDir, got %v", err)
		}
	})

	t.Run("no table of mounts allows no temporary path", func(t *testing.T) {
		m := createAppImageMachine(t)
		image := readImageMount(m.link, filepath.Join(m.temp, "missing"))
		_, err := validateExecutablePath(filepath.Join(m.image, "usr", "bin", "plugins", "ocr"), "bin/ocr", image)
		if !errors.Is(err, ErrProhibitedTempDir) {
			t.Fatalf("expected ErrProhibitedTempDir, got %v", err)
		}
	})
}

func TestParseMountInfoUnescapesMountPoints(t *testing.T) {
	mounts := parseMountInfo(`41 30 0:41 / /tmp/.mount_a\040b ro,nosuid - fuse.a\040b.AppImage a ro` + "\n")
	if len(mounts) != 1 {
		t.Fatalf("got %d mounts, want 1", len(mounts))
	}
	if got := mounts[0].point; got != "/tmp/.mount_a b" {
		t.Fatalf("got mount point %q", got)
	}
	if !mounts[0].readOnly {
		t.Fatalf("expected the mount to be read-only")
	}
}
