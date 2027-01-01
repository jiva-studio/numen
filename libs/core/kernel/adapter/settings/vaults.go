package settings

import (
	"fmt"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// Vaults is the settings section of the vaults of this installation: Folder is where the folders of new
// vaults are made, and empty means the Documents folder of the system.
type Vaults struct {
	Folder string `json:"folder"`
}

// Texts holds the string settings of the shell that stand alone in their section of the file, by their
// declared key: compute.device, logging.level, keys.credentialsFile and vaults.folder, the JSON of
// launch.rules while the file has rules, and the language and tab position the windows read.
type Texts map[string]string

func (d *AppDeclaration) createTexts() Texts {
	return Texts{
		keyLanguage:        d.getString(keyLanguage),
		keyTabsPosition:    d.getString(keyTabsPosition),
		keyDevice:          d.getString(keyDevice),
		keyLogLevel:        d.getString(keyLogLevel),
		keyCredentialsFile: d.getString(keyCredentialsFile),
		keyVaultsFolder:    d.getString(keyVaultsFolder),
	}
}

func (t *Texts) set(key, text string) {
	if *t == nil {
		*t = Texts{}
	}
	(*t)[key] = text
}

func GetNewVaultsFolder(file File) string {
	value, _ := NewValues(&file).GetValue(settingsdomain.AppOwner, "vaults", "folder")
	text, isText := value.(string)
	if !isText {
		return ""
	}
	return text
}

// NewNewVaultsFolderReader creates the reading of the setting Folder for new vaults. It reads the settings on
// each call and reports a failed read to handle.
func NewNewVaultsFolderReader(read func() (File, error), handle func(error)) func() string {
	return func() string {
		file, err := read()
		if err != nil {
			handle(fmt.Errorf("read settings: %w", err))
		}
		return GetNewVaultsFolder(file)
	}
}
