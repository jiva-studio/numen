package catalog_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalogtest"
)

func privateEntry(id string, state catalog.State, kinds ...string) catalog.Entry {
	one := entry(id, "1.0.0", state, kinds...)
	one.IsPublic = false
	return one
}

func TestAPrivatePluginThatIsNotOnDiskIsNotListed(t *testing.T) {
	service := newService(t, catalogtest.NewFakeSource("remote",
		privateEntry("org.example.hidden", catalog.StateAvailable, "hidden"),
		entry("org.example.shown", "1.0.0", catalog.StateAvailable, "shown")))

	listing := list(t, service)
	_, getErr := service.Get(t.Context(), "org.example.hidden")
	_, installErr := service.PrepareInstall(t.Context(), "org.example.hidden")

	if _, ok := find(listing, "org.example.hidden"); ok {
		t.Error("a private plugin that is not on disk is listed")
	}
	if _, ok := find(listing, "org.example.shown"); !ok {
		t.Error("a public plugin is not listed")
	}
	if !errors.Is(getErr, catalog.ErrNotFound) || !errors.Is(installErr, catalog.ErrNotFound) {
		t.Errorf("Get = %v, PrepareInstall = %v; want ErrNotFound", getErr, installErr)
	}
}

func TestAPrivatePluginOnDiskIsListed(t *testing.T) {
	service := newService(t, catalogtest.NewFakeSource("local",
		privateEntry("org.example.installed", catalog.StateInstalled),
		privateEntry("org.example.disabled", catalog.StateDisabled)))

	listing := list(t, service)

	for _, id := range []string{"org.example.installed", "org.example.disabled"} {
		if _, ok := find(listing, id); !ok {
			t.Errorf("%s is on disk and not listed", id)
		}
	}
}

func TestAKindOfTabIsNotFoundInAPrivatePluginThatIsNotOnDisk(t *testing.T) {
	service := newService(t, catalogtest.NewFakeSource("remote",
		privateEntry("org.example.hidden", catalog.StateAvailable, "plex")))

	_, err := service.FindByTabKind(t.Context(), "plex")

	if !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("FindByTabKind = %v, want ErrNotFound", err)
	}
}
