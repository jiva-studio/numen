package themefiles

import themedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/theme"

// Folder is the presets and the folder of the user's themes, opened again at each read of the folder: a
// folder removed since is made again, and a failure to make it goes to report each time. The presets ship
// inside the binary and open nothing.
type Folder struct {
	open   func() (Files, error)
	report func(error)
}

// NewFolder returns the folder that open opens.
func NewFolder(open func() (Files, error), report func(error)) Folder {
	return Folder{open: open, report: report}
}

func (f Folder) ListPresets() []themedomain.File { return Files{}.ListPresets() }

func (f Folder) ReadPreset(title string) (string, error) { return Files{}.ReadPreset(title) }

// ListOwnThemes returns the themes of the folder as Files.ListOwnThemes does.
func (f Folder) ListOwnThemes() []themedomain.File { return f.get().ListOwnThemes() }

// ReadOwnTheme returns the stylesheet of the title as Files.ReadOwnTheme does.
func (f Folder) ReadOwnTheme(title string) (string, error) { return f.get().ReadOwnTheme(title) }

func (f Folder) get() Files {
	files, err := f.open()
	if err != nil {
		f.report(err)
	}
	return files
}
