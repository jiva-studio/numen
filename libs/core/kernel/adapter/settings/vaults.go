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

// Texts holds the string settings of the shell that no struct of a section holds, by their
// declared key: logging.level, keys.credentialsFile, vaults.folder and search.source, and the JSON of launch.rules
// while the file has rules.
type Texts map[string]string

// DefaultTexts returns the texts the declaration of the shell gives.
func DefaultTexts() Texts {
	return Texts{
		keyLogLevel:        getAppString(keyLogLevel),
		keyCredentialsFile: getAppString(keyCredentialsFile),
		keyVaultsFolder:    getAppString(keyVaultsFolder),
		keySource:          getAppString(keySource),
	}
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
