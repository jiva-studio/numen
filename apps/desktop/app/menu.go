package app

import "github.com/wailsapp/wails/v3/pkg/application"

func makeApplicationMenu(goos string) *application.Menu {
	// Empty everywhere but on macOS, where the system needs a menu for Cmd+C, Cmd+V and Cmd+Q.
	// A menu item takes its key before the page sees it, so the Delete item loses Backspace there.
	menu := application.NewMenu()
	if goos != "darwin" {
		return menu
	}

	appMenu := menu.AddSubmenu(appName)
	appMenu.AddRole(application.About)
	appMenu.AddSeparator()
	appMenu.AddRole(application.ServicesMenu)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Hide)
	appMenu.AddRole(application.HideOthers)
	appMenu.AddRole(application.ShowAll)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Quit)

	editMenu := menu.AddSubmenu("Edit")
	editMenu.AddRole(application.Undo)
	editMenu.AddRole(application.Redo)
	editMenu.AddSeparator()
	editMenu.AddRole(application.Cut)
	editMenu.AddRole(application.Copy)
	editMenu.AddRole(application.Paste)
	editMenu.AddRole(application.Delete)
	editMenu.AddRole(application.SelectAll)
	editMenu.FindByRole(application.Delete).RemoveAccelerator()

	windowMenu := menu.AddSubmenu("Window")
	menu.ItemAt(2).SetRole(application.WindowMenu)
	windowMenu.AddRole(application.Minimise)

	return menu
}
