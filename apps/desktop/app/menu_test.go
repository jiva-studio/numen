package app

import (
	"slices"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// makeMacMenu builds the macOS menu. The role constructors read the application name, so the application exists first.
func makeMacMenu(t *testing.T) *application.Menu {
	t.Helper()
	application.New(application.Options{Name: appName})
	return makeApplicationMenu("darwin")
}

func getKey(accelerator string) string {
	return application.NewMenuItem("").SetAccelerator(accelerator).GetAccelerator()
}

func listItems(menu *application.Menu) []*application.MenuItem {
	var items []*application.MenuItem
	for i := 0; menu.ItemAt(i) != nil; i++ {
		items = append(items, menu.ItemAt(i))
	}
	return items
}

func getSubmenu(t *testing.T, menu *application.Menu, index int) *application.Menu {
	t.Helper()
	item := menu.ItemAt(index)
	if item == nil || item.GetSubmenu() == nil {
		t.Fatalf("menu bar has no submenu at %d", index)
	}
	return item.GetSubmenu()
}

func listKeys(menu *application.Menu) []string {
	var keys []string
	for _, item := range listItems(menu) {
		if key := item.GetAccelerator(); key != "" {
			keys = append(keys, key)
		}
		if item.GetSubmenu() != nil {
			keys = append(keys, listKeys(item.GetSubmenu())...)
		}
	}
	return keys
}

func TestApplicationMenu_OnMacOSHasTheAppEditAndWindowMenusOnly(t *testing.T) {
	menu := makeMacMenu(t)

	var labels []string
	for _, item := range listItems(menu) {
		labels = append(labels, item.Label())
	}
	if want := []string{appName, "Edit", "Window"}; !slices.Equal(labels, want) {
		t.Fatalf("menu bar = %q, want %q", labels, want)
	}
}

func TestApplicationMenu_OnMacOSHasNoBrowserItems(t *testing.T) {
	menu := makeMacMenu(t)

	roles := map[string]application.Role{
		"Reload":           application.Reload,
		"ForceReload":      application.ForceReload,
		"OpenDevTools":     application.OpenDevTools,
		"ResetZoom":        application.ResetZoom,
		"ZoomIn":           application.ZoomIn,
		"ZoomOut":          application.ZoomOut,
		"ToggleFullscreen": application.ToggleFullscreen,
		"FullScreen":       application.FullScreen,
		"CloseWindow":      application.CloseWindow,
		"Help":             application.Help,
	}
	for name, role := range roles {
		if menu.FindByRole(role) != nil {
			t.Errorf("menu has the %s item", name)
		}
	}
	if menu.FindByLabel("Learn More") != nil {
		t.Errorf("menu has the Learn More item")
	}
}

func TestApplicationMenu_OnMacOSHasTheAppItems(t *testing.T) {
	appMenu := getSubmenu(t, makeMacMenu(t), 0)

	roles := map[string]application.Role{
		"About":      application.About,
		"Services":   application.ServicesMenu,
		"Hide":       application.Hide,
		"HideOthers": application.HideOthers,
		"ShowAll":    application.ShowAll,
		"Quit":       application.Quit,
	}
	for name, role := range roles {
		if appMenu.FindByRole(role) == nil {
			t.Errorf("app menu has no %s item", name)
		}
	}
	if quit := appMenu.FindByRole(application.Quit); quit != nil && quit.GetAccelerator() != getKey("CmdOrCtrl+q") {
		t.Errorf("Quit key = %q, want %q", quit.GetAccelerator(), getKey("CmdOrCtrl+q"))
	}
	if appMenu.FindByRole(application.UnHide) != nil {
		t.Errorf("app menu has the UnHide item, which does nothing on macOS")
	}
}

func TestApplicationMenu_OnMacOSHasTheEditItemsWithTheirKeys(t *testing.T) {
	menu := makeMacMenu(t)
	editMenu := getSubmenu(t, menu, 1)

	cases := []struct {
		name string
		role application.Role
		key  string
	}{
		{"Undo", application.Undo, "CmdOrCtrl+z"},
		{"Redo", application.Redo, "CmdOrCtrl+Shift+z"},
		{"Cut", application.Cut, "CmdOrCtrl+x"},
		{"Copy", application.Copy, "CmdOrCtrl+c"},
		{"Paste", application.Paste, "CmdOrCtrl+v"},
		{"SelectAll", application.SelectAll, "CmdOrCtrl+a"},
	}
	for _, c := range cases {
		item := editMenu.FindByRole(c.role)
		if item == nil {
			t.Errorf("Edit has no %s item", c.name)
			continue
		}
		if got, want := item.GetAccelerator(), getKey(c.key); got != want {
			t.Errorf("%s key = %q, want %q", c.name, got, want)
		}
	}
	if menu.FindByRole(application.PasteAndMatchStyle) != nil {
		t.Errorf("menu has the Paste and Match Style item")
	}
	if menu.FindByRole(application.SpeechMenu) != nil {
		t.Errorf("menu has the Speech submenu")
	}
}

func TestApplicationMenu_OnMacOSLeavesDeleteWithoutAKey(t *testing.T) {
	editMenu := getSubmenu(t, makeMacMenu(t), 1)

	item := editMenu.FindByRole(application.Delete)
	if item == nil {
		t.Fatalf("Edit has no Delete item")
	}
	if key := item.GetAccelerator(); key != "" {
		t.Errorf("Delete key = %q, want none so Backspace reaches the page", key)
	}
}

func TestApplicationMenu_OnMacOSHasMinimiseInTheWindowMenu(t *testing.T) {
	menu := makeMacMenu(t)
	windowMenu := getSubmenu(t, menu, 2)

	minimise := windowMenu.FindByRole(application.Minimise)
	if minimise == nil {
		t.Fatalf("Window has no Minimise item")
	}
	if got, want := minimise.GetAccelerator(), getKey("CmdOrCtrl+m"); got != want {
		t.Errorf("Minimise key = %q, want %q", got, want)
	}
	if menu.FindByRole(application.WindowMenu) != menu.ItemAt(2) {
		t.Errorf("the Window submenu does not carry the WindowMenu role, so macOS does not list the windows there")
	}
}

func TestApplicationMenu_OnMacOSTakesOnlyTheSystemKeys(t *testing.T) {
	menu := makeMacMenu(t)

	var want []string
	for _, accelerator := range []string{
		"CmdOrCtrl+z", "CmdOrCtrl+Shift+z", "CmdOrCtrl+x", "CmdOrCtrl+c", "CmdOrCtrl+v", "CmdOrCtrl+a",
		"CmdOrCtrl+h", "CmdOrCtrl+OptionOrAlt+h", "CmdOrCtrl+q", "CmdOrCtrl+m",
	} {
		want = append(want, getKey(accelerator))
	}
	got := listKeys(menu)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("menu keys = %q, want %q", got, want)
	}

	for _, accelerator := range []string{
		"CmdOrCtrl+n", "CmdOrCtrl+Shift+n", "CmdOrCtrl+g", "CmdOrCtrl+Shift+c", "CmdOrCtrl+w", "CmdOrCtrl+Shift+w",
		"CmdOrCtrl+k", "CmdOrCtrl+p", "CmdOrCtrl+Shift+a", "CmdOrCtrl+Shift+e", "CmdOrCtrl+OptionOrAlt+e",
		"CmdOrCtrl+Shift+x", "CmdOrCtrl+Shift+p",
	} {
		if slices.Contains(got, getKey(accelerator)) {
			t.Errorf("menu takes %q, which the window uses", getKey(accelerator))
		}
	}
}

func TestApplicationMenu_IsEmptyOffMacOS(t *testing.T) {
	application.New(application.Options{Name: appName})
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			if item := makeApplicationMenu(goos).ItemAt(0); item != nil {
				t.Errorf("menu on %s has %q", goos, item.Label())
			}
		})
	}
}
