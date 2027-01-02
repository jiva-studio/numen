package manifestjson

import (
	"fmt"
	"io/fs"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// ReadHelpFile returns the text of a help file of the plugin in dir. The file is resolved through
// symbolic links and must be a regular UTF-8 file inside the folder, of at most manifest.MaxHelpSize bytes.
func ReadHelpFile(dir, file string) (string, error) {
	if err := manifest.CheckHelpFile(file); err != nil {
		return "", err
	}
	text, err := readFolderFile(dir, file, manifest.MaxHelpSize)
	return checkHelpText(file, text, err)
}

// ReadBuiltInHelpFile returns the text of a help file of a plugin linked into the binary, from files, the
// files of the plugin rooted at its folder, under the rules of ReadHelpFile.
func ReadBuiltInHelpFile(files fs.FS, file string) (string, error) {
	if err := manifest.CheckHelpFile(file); err != nil {
		return "", err
	}
	text, err := readBuiltInFile(files, file, manifest.MaxHelpSize)
	return checkHelpText(file, text, err)
}

func checkHelpText(file, text string, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if !utf8.ValidString(text) {
		return "", fmt.Errorf("help file %s: %w", file, errNotUTF8)
	}
	return text, nil
}

func newHelpTopics(wire []*v1.ManifestHelpTopic) manifest.HelpTopics {
	var out manifest.HelpTopics
	for _, one := range wire {
		out = append(out, manifest.HelpTopic{
			ID: one.GetId(), Title: one.GetTitle(), Description: one.GetDescription(), File: one.GetFile(), Targets: one.GetTargets(),
		})
	}
	return out
}
