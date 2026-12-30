package vault_test

import (
	"errors"
	"testing"

	vault "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
)

func TestCheckVaultPathRefusesSensitiveFolders(t *testing.T) {
	t.Parallel()
	const posixHome = "/home/alice"
	const windowsHome = `C:\Users\alice`

	cases := []struct {
		name string
		root string
		home string
	}{
		{"posix root", "/", posixHome},
		{"posix root repeated slashes", "///", posixHome},
		{"windows drive root lowercase a", `a:\`, windowsHome},
		{"windows drive root lowercase z", `z:\`, windowsHome},
		{"windows drive root uppercase A", `A:\`, windowsHome},
		{"windows drive root uppercase Z", `Z:\`, windowsHome},
		{"windows drive root slashed", "C:/", windowsHome},
		{"home folder itself", "/home/alice", posixHome},
		{"home folder with trailing slash", "/home/alice/", posixHome},
		{"windows home folder itself", `C:\Users\alice`, windowsHome},
		{"windows home lowercase drive", `c:\Users\alice`, windowsHome},
		{"hidden ssh folder", "/home/alice/.ssh", posixHome},
		{"hidden aws folder", "/home/alice/.aws", posixHome},
		{"hidden config folder", "/home/alice/.config", posixHome},
		{"nested inside hidden ssh", "/home/alice/.ssh/keys", posixHome},
		{"nested inside hidden config", "/home/alice/.config/gcloud", posixHome},
		{"hidden folder under root home", "/.ssh", "/"},
		{"windows hidden ssh folder", `C:\Users\alice\.ssh`, windowsHome},
		{"windows nested hidden folder", `C:\Users\alice\.config\gcloud`, windowsHome},
		{"etc", "/etc", posixHome},
		{"etc nested", "/etc/ssh", posixHome},
		{"etc uppercase", "/ETC/ssh", posixHome},
		{"var", "/var", posixHome},
		{"var log", "/var/log", posixHome},
		{"var folders root", "/var/folders", posixHome},
		{"var tmp root", "/var/tmp", posixHome},
		{"usr", "/usr", posixHome},
		{"usr local", "/usr/local", posixHome},
		{"bin", "/bin", posixHome},
		{"sbin", "/sbin", posixHome},
		{"lib", "/lib", posixHome},
		{"lib64", "/lib64", posixHome},
		{"boot", "/boot", posixHome},
		{"dev", "/dev", posixHome},
		{"dev shm root", "/dev/shm", posixHome},
		{"proc", "/proc", posixHome},
		{"sys", "/sys", posixHome},
		{"run", "/run", posixHome},
		{"root", "/root", posixHome},
		{"macos System", "/System", posixHome},
		{"macos System nested", "/System/Library", posixHome},
		{"macos Library", "/Library", posixHome},
		{"macos Applications", "/Applications", posixHome},
		{"macos private etc", "/private/etc", posixHome},
		{"macos private var", "/private/var", posixHome},
		{"macos private var db", "/private/var/db", posixHome},
		{"macos private var folders root", "/private/var/folders", posixHome},
		{"macos private var tmp root", "/private/var/tmp", posixHome},
		{"ios folder of the user", "/var/mobile/Library/Notes", posixHome},
		{"ios private folder of the user", "/private/var/mobile/Library/Notes", posixHome},
		{"ios containers root", "/var/mobile/Containers", posixHome},
		{"ios private containers root", "/private/var/mobile/Containers", posixHome},
		{"ios private containers root with trailing slash", "/private/var/mobile/Containers/", posixHome},
		{"ios containers near-miss", "/private/var/mobile/ContainersOld/notes", posixHome},
		{"windows folder", `C:\Windows`, windowsHome},
		{"windows system32", `C:\Windows\System32`, windowsHome},
		{"windows lowercase", `c:\windows\system32`, windowsHome},
		{"windows program files", `C:\Program Files`, windowsHome},
		{"windows program files nested", `C:\Program Files\App`, windowsHome},
		{"windows program files x86", `C:\Program Files (x86)`, windowsHome},
		{"windows program data", `C:\ProgramData`, windowsHome},
		{"windows other drive program data", `D:\ProgramData\Keys`, windowsHome},
		{"empty home still refuses system folder", "/etc", ""},
		{"empty home still refuses root", "/", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := vault.CheckVaultPath(tc.root, tc.home)
			if !errors.Is(err, vault.ErrInvalidPath) {
				t.Errorf("CheckVaultPath(%q, %q) = %v, want ErrInvalidPath", tc.root, tc.home, err)
			}
		})
	}
}

func TestCheckVaultPathAllowsOrdinaryFolders(t *testing.T) {
	t.Parallel()
	const posixHome = "/home/alice"
	const windowsHome = `C:\Users\alice`
	const iosHome = "/var/mobile/Containers/Data/Application/6F1B2C3D-0000-4000-8000-000000000000"

	cases := []struct {
		name string
		root string
		home string
	}{
		{"folder in home", "/home/alice/Notes", posixHome},
		{"nested folder in home", "/home/alice/Documents/Vault", posixHome},
		{"hidden folder inside ordinary home folder", "/home/alice/Notes/.archive", posixHome},
		{"sibling home prefix near-miss", "/home/alice2/.ssh", posixHome},
		{"tmp folder", "/tmp/TestVault/notes", posixHome},
		{"macos private tmp folder", "/private/tmp/TestVault/notes", posixHome},
		{"macos var folders temp dir", "/var/folders/ab/cd/T/TestVault/notes", posixHome},
		{"macos private var folders temp dir", "/private/var/folders/ab/cd/T/TestVault/notes", posixHome},
		{"var tmp subdir", "/var/tmp/TestVault/notes", posixHome},
		{"private var tmp subdir", "/private/var/tmp/TestVault/notes", posixHome},
		{"ios app data", iosHome + "/Library/Application Support/numen/vault", iosHome},
		{"ios private app data", "/private" + iosHome + "/Library/Application Support/numen/vault", "/private" + iosHome},
		{"dev shm subdir", "/dev/shm/TestVault/notes", posixHome},
		{"system prefix near-miss etcetera", "/etcetera", posixHome},
		{"system prefix near-miss variable", "/variable/notes", posixHome},
		{"windows user notes", `C:\Users\alice\Notes`, windowsHome},
		{"windows system prefix near-miss", `C:\WindowsNotes`, windowsHome},
		{"windows temp dir", `C:\Users\runneradmin\AppData\Local\Temp\Test1\notes`, windowsHome},
		{"empty home allows ordinary folder", "/tmp/vault", ""},
		{"empty home skips home check", "/home/alice/.ssh", ""},
		{"non-alpha before A not treated as drive root", "@:/", ""},
		{"non-alpha after Z not treated as drive root", "[:/", ""},
		{"non-alpha before a not treated as drive root", "`:/", ""},
		{"non-alpha after z not treated as drive root", "{:/", ""},
		{"short non-drive path", "ab", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := vault.CheckVaultPath(tc.root, tc.home); err != nil {
				t.Errorf("CheckVaultPath(%q, %q) = %v, want nil", tc.root, tc.home, err)
			}
		})
	}
}
