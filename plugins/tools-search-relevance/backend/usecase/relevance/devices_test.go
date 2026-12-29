package relevance_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/calibrate"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/relevance"
)

const filesChanged = "onFilesChanged:physics"

func startSession(t *testing.T) (*relevance.Session, vaultStub) {
	t.Helper()
	floors, vault := newFloors(0.4)
	session := relevance.NewSession()
	session.Start(floors, &testsupport.Tasks{})
	return session, vault
}

// copyManualFloors makes the declared files of the other device those of the first one, as Numen Sync does.
func copyManualFloors(from, to vaultStub) {
	for name := range to.folder.Files {
		if strings.HasPrefix(name, "manual-") {
			delete(to.folder.Files, name)
		}
	}
	for name, content := range from.folder.Files {
		if strings.HasPrefix(name, "manual-") {
			to.folder.Files[name] = bytes.Clone(content)
		}
	}
}

func TestAManualFloorIsAppliedAndClearedOnTheOtherDevice(t *testing.T) {
	laptop, laptopVault := startSession(t)
	desktop, desktopVault := startSession(t)
	if _, err := laptop.Set(t.Context(), true, 0.7); err != nil {
		t.Fatal(err)
	}
	copyManualFloors(laptopVault, desktopVault)

	if err := desktop.HandleEvent(t.Context(), filesChanged); err != nil {
		t.Fatal(err)
	}
	if stored, _ := desktopVault.search.GetStoredFloor(modelRecipe); stored != 0.7 {
		t.Errorf("the other device applies %v, want 0.7", stored)
	}
	if len(desktopVault.search.EmbeddedBatches) != 0 {
		t.Error("the vault was measured")
	}

	if _, err := laptop.Set(t.Context(), false, 0); err != nil {
		t.Fatal(err)
	}
	copyManualFloors(laptopVault, desktopVault)
	if err := desktop.HandleEvent(t.Context(), filesChanged); err != nil {
		t.Fatal(err)
	}
	if stored, found := desktopVault.search.GetStoredFloor(modelRecipe); found {
		t.Errorf("the other device applies %v after the floor was cleared, want the hint", stored)
	}
}

func TestTheMeasurementOfADeviceStaysBesideAManualFloorThatArrives(t *testing.T) {
	laptop, laptopVault := startSession(t)
	desktop, desktopVault := startSession(t)
	if _, _, err := desktop.Calibrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := laptop.Set(t.Context(), true, 0.7); err != nil {
		t.Fatal(err)
	}
	copyManualFloors(laptopVault, desktopVault)

	state, err := desktop.Get(t.Context())
	if err != nil || !state.IsManual || state.ManualFloor != 0.7 || state.Calibration == nil {
		t.Errorf("got %+v, %v, want the manual floor and the measurement", state, err)
	}
}

func TestAFileChangeWithoutAModelIsIgnored(t *testing.T) {
	session, vault := startSession(t)
	vault.search.StateErr = host.ErrNoSearchSource
	if err := session.HandleEvent(t.Context(), filesChanged); err != nil {
		t.Errorf("got %v, want no error", err)
	}
	vault.search.StateErr = host.ErrPermissionDenied
	if err := session.HandleEvent(t.Context(), filesChanged); err == nil {
		t.Error("the failure of the host was dropped")
	}
	if err := relevance.NewSession().HandleEvent(t.Context(), filesChanged); err != nil {
		t.Errorf("an event before the start gave %v", err)
	}
}
