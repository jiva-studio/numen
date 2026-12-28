package settings

import (
	"fmt"
	"strconv"

	"golang.org/x/text/language"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const (
	keySpeechLanguage     = "speech.language"
	defaultSpeechLanguage = "en"
)

// WriteDeviceLanguage gives speech.language its first value, the language of the device.
type WriteDeviceLanguage struct {
	read  UncheckedReader
	app   AppDeclarations
	write *WriteSettings
}

// NewWriteDeviceLanguage makes the use case over the settings file and the languages the application declares.
func NewWriteDeviceLanguage(read UncheckedReader, app AppDeclarations, write *WriteSettings) *WriteDeviceLanguage {
	return &WriteDeviceLanguage{read: read, app: app, write: write}
}

// Execute writes the declared language closest to the BCP-47 tag of the device, English where none is close, and
// writes nothing where the setting holds a value.
func (u *WriteDeviceLanguage) Execute(device string) error {
	stored, err := u.read()
	if err != nil {
		return fmt.Errorf("read the dictation language: %w", err)
	}
	path := settingsdomain.GetAppPath(keySpeechLanguage)
	if _, isSet := stored.GetValue(path...); isSet {
		return nil
	}
	declared, _ := manifest.Settings(u.app.GetAppDeclaration()).Get(keySpeechLanguage)
	chosen := findClosestLanguage(device, declared.Options)
	return u.write.Execute([]settingsdomain.Setting{{Path: path, JSON: strconv.Quote(chosen)}})
}

func findClosestLanguage(device string, options manifest.SettingOptions) string {
	wanted, err := language.Parse(device)
	if err != nil || len(options) == 0 {
		return defaultSpeechLanguage
	}
	supported := make([]language.Tag, 0, len(options))
	for _, one := range options {
		supported = append(supported, language.Make(one.Value))
	}
	matched, index, confidence := language.NewMatcher(supported).Match(wanted)
	wantedBase, _ := wanted.Base()
	matchedBase, _ := matched.Base()
	if confidence < language.High && wantedBase != matchedBase {
		return defaultSpeechLanguage
	}
	return options[index].Value
}
