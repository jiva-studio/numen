package app

import "github.com/wailsapp/wails/v3/pkg/application"

func makeApplicationMenu(goos string) *application.Menu {
	// Empty everywhere but on macOS, where the system needs a menu for Cmd+C, Cmd+V and Cmd+Q.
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
