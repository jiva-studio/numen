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
		if !menu.ItemAt(i).IsSeparator() {
			items = append(items, menu.ItemAt(i))
		}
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

type menuEntry struct {
	name string
	role application.Role
	key  string
}

// checkEntries fails unless the menu holds exactly these items, in this order, each with its key.
func checkEntries(t *testing.T, menuName string, menu *application.Menu, want []menuEntry) {
	t.Helper()
	items := listItems(menu)
	var labels []string
	for _, item := range items {
		labels = append(labels, item.Label())
	}
	if len(items) != len(want) {
		t.Fatalf("%s holds %q, want %d items", menuName, labels, len(want))
	}
	for i, entry := range want {
		if menu.FindByRole(entry.role) != items[i] {
			t.Errorf("%s item %d is %q, want %s", menuName, i, labels[i], entry.name)
			continue
		}
		if got, want := items[i].GetAccelerator(), getKey(entry.key); got != want {
			t.Errorf("%s key = %q, want %q", entry.name, got, want)
		}
	}
}

func TestApplicationMenu_OnMacOSHasTheAppAndEditMenusOnly(t *testing.T) {
	menu := makeMacMenu(t)

	var labels []string
	for _, item := range listItems(menu) {
		labels = append(labels, item.Label())
	}
	if want := []string{appName, "Edit"}; !slices.Equal(labels, want) {
		t.Fatalf("menu bar = %q, want %q", labels, want)
	}
}

func TestApplicationMenu_OnMacOSHasOnlyQuitInTheAppMenu(t *testing.T) {
	appMenu := getSubmenu(t, makeMacMenu(t), 0)

	checkEntries(t, "app menu", appMenu, []menuEntry{
		{"Quit", application.Quit, "CmdOrCtrl+q"},
	})
}

func TestApplicationMenu_OnMacOSHasOnlyTheTextEditingItemsInTheEditMenu(t *testing.T) {
	editMenu := getSubmenu(t, makeMacMenu(t), 1)

	checkEntries(t, "Edit", editMenu, []menuEntry{
		{"Undo", application.Undo, "CmdOrCtrl+z"},
		{"Redo", application.Redo, "CmdOrCtrl+Shift+z"},
		{"Cut", application.Cut, "CmdOrCtrl+x"},
		{"Copy", application.Copy, "CmdOrCtrl+c"},
		{"Paste", application.Paste, "CmdOrCtrl+v"},
		{"Select All", application.SelectAll, "CmdOrCtrl+a"},
	})
}

func TestApplicationMenu_OnMacOSHasNoBrowserOrWindowItems(t *testing.T) {
	menu := makeMacMenu(t)

	roles := map[string]application.Role{
		"About":              application.About,
		"Services":           application.ServicesMenu,
		"Hide":               application.Hide,
		"HideOthers":         application.HideOthers,
		"ShowAll":            application.ShowAll,
		"UnHide":             application.UnHide,
		"Delete":             application.Delete,
		"PasteAndMatchStyle": application.PasteAndMatchStyle,
		"Speech":             application.SpeechMenu,
		"WindowMenu":         application.WindowMenu,
		"Minimise":           application.Minimise,
		"Zoom":               application.Zoom,
		"BringAllToFront":    application.BringAllToFront,
		"FileMenu":           application.FileMenu,
		"CloseWindow":        application.CloseWindow,
		"ViewMenu":           application.ViewMenu,
		"Reload":             application.Reload,
		"ForceReload":        application.ForceReload,
		"OpenDevTools":       application.OpenDevTools,
		"ResetZoom":          application.ResetZoom,
		"ZoomIn":             application.ZoomIn,
		"ZoomOut":            application.ZoomOut,
		"ToggleFullscreen":   application.ToggleFullscreen,
		"FullScreen":         application.FullScreen,
		"HelpMenu":           application.HelpMenu,
		"Help":               application.Help,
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

func TestApplicationMenu_OnMacOSTakesOnlyTheSystemKeys(t *testing.T) {
	var want []string
	for _, accelerator := range []string{
		"CmdOrCtrl+q",
		"CmdOrCtrl+z", "CmdOrCtrl+Shift+z", "CmdOrCtrl+x", "CmdOrCtrl+c", "CmdOrCtrl+v", "CmdOrCtrl+a",
	} {
		want = append(want, getKey(accelerator))
	}
	got := listKeys(makeMacMenu(t))
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("menu keys = %q, want %q", got, want)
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
