package settings_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
)

func TestTheFolderForNewVaultsIsEmptyWhereNothingWasSet(t *testing.T) {
	t.Parallel()
	file := settings.NewAppDeclaration().CreateDefaultFile()

	if got := settings.GetNewVaultsFolder(file); got != "" {
		t.Errorf("the folder for new vaults is %q, want none", got)
	}
}

func TestTheFolderForNewVaultsIsReadFromTheFile(t *testing.T) {
	t.Parallel()
	file := readFileWith(t, `{"app":{"vaults":{"folder":"/srv/vaults"}}}`)

	if got := settings.GetNewVaultsFolder(file); got != "/srv/vaults" {
		t.Errorf("the folder for new vaults is %q, want /srv/vaults", got)
	}
}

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

func TestAFolderForNewVaultsThatIsNotTextIsIgnored(t *testing.T) {
	t.Parallel()
	file := readFileWith(t, `{"app":{"vaults":{"folder":7}}}`)

	if got := settings.GetNewVaultsFolder(file); got != "" {
		t.Errorf("the folder for new vaults is %q, want none", got)
	}
}
