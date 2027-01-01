package settings_test

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
)

func TestNewVaultsFolder_AfterRewrite_IsUnchanged(t *testing.T) {
	t.Parallel()
	file := readFileWith(t, `{"app":{"vaults":{"folder":"/srv/vaults"}}}`)

	written, err := file.WriteJSON()
	if err != nil {
		t.Fatal(err)
	}
	again := readFileWith(t, written)

	if got := settings.GetNewVaultsFolder(again); got != "/srv/vaults" {
		t.Errorf("the folder for new vaults after a write is %q, want /srv/vaults", got)
	}
}

func TestVaultFolderReaderRefreshesAndReportsReadErrors(t *testing.T) {
	t.Parallel()
	file := readFileWith(t, `{"app":{"vaults":{"folder":"/srv/vaults"}}}`)
	var readErr error
	var reported []error
	read := settings.NewNewVaultsFolderReader(func() (settings.File, error) {
		return file, readErr
	}, func(err error) {
		reported = append(reported, err)
	})
	if got := read(); got != "/srv/vaults" || len(reported) != 0 {
		t.Errorf("folder = %q, errors = %v", got, reported)
	}
	file = readFileWith(t, `{"app":{"vaults":{"folder":"/srv/other"}}}`)
	if got := read(); got != "/srv/other" || len(reported) != 0 {
		t.Errorf("updated folder = %q, errors = %v", got, reported)
	}
	file, readErr = settings.File{}, fs.ErrPermission
	if got := read(); got != "" || len(reported) != 1 || !errors.Is(reported[0], fs.ErrPermission) {
		t.Errorf("folder after a failed read = %q, errors = %v", got, reported)
	}
}

func TestAFolderForNewVaultsThatIsNotTextIsIgnored(t *testing.T) {
	t.Parallel()
	file := readFileWith(t, `{"app":{"vaults":{"folder":7}}}`)

	if got := settings.GetNewVaultsFolder(file); got != "" {
		t.Errorf("the folder for new vaults is %q, want none", got)
	}
}
