package desktophost

import (
	"slices"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const testAppName = "numen"

func makeMacMenu(t *testing.T) *application.Menu {
	// The role constructors read the application name, so the application exists first.
	t.Helper()
	application.New(application.Options{Name: testAppName})
	return NewApplicationMenu(testAppName, "darwin")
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
	if want := []string{testAppName, "Edit"}; !slices.Equal(labels, want) {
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

func TestApplicationMenu_OnMacOSHasOnlyTheSystemKeys(t *testing.T) {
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

func TestApplicationMenu_OnMacOSUsesGivenAppName(t *testing.T) {
	const name = "numen-cards"
	application.New(application.Options{Name: name})
	menu := NewApplicationMenu(name, "darwin")

	var labels []string
	for _, item := range listItems(menu) {
		labels = append(labels, item.Label())
	}
	if want := []string{name, "Edit"}; !slices.Equal(labels, want) {
		t.Fatalf("menu bar = %q, want %q", labels, want)
	}
}

func TestApplicationMenu_IsEmptyOffMacOS(t *testing.T) {
	application.New(application.Options{Name: testAppName})
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			if item := NewApplicationMenu(testAppName, goos).ItemAt(0); item != nil {
				t.Errorf("menu on %s has %q", goos, item.Label())
			}
		})
	}
}

// Undo and Redo stand apart from the clipboard items, as in every Mac application's Edit menu.
func TestApplicationMenu_OnMacOSSeparatesUndoAndRedoFromTheClipboardItems(t *testing.T) {
	editMenu := getSubmenu(t, makeMacMenu(t), 1)

	var separators []int
	for i := 0; editMenu.ItemAt(i) != nil; i++ {
		if editMenu.ItemAt(i).IsSeparator() {
			separators = append(separators, i)
		}
	}
	if want := []int{2}; !slices.Equal(separators, want) {
		t.Errorf("the Edit menu has separators at %v, want %v", separators, want)
	}
}
