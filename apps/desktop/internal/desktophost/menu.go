package desktophost

import "github.com/wailsapp/wails/v3/pkg/application"

// NewApplicationMenu returns the application menu for goos.
// On macOS it includes the app and Edit menus required for Cmd+C, Cmd+V and Cmd+Q.
func NewApplicationMenu(appName, goos string) *application.Menu {
	menu := application.NewMenu()
	if goos != "darwin" {
		return menu
	}

	appMenu := menu.AddSubmenu(appName)
	appMenu.AddRole(application.Quit)

	editMenu := menu.AddSubmenu("Edit")
	editMenu.AddRole(application.Undo)
	editMenu.AddRole(application.Redo)
	editMenu.AddSeparator()
	editMenu.AddRole(application.Cut)
	editMenu.AddRole(application.Copy)
	editMenu.AddRole(application.Paste)
	editMenu.AddRole(application.SelectAll)

	return menu
}
