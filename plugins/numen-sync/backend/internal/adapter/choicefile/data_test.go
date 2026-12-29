package choicefile_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/choicefile"
)

func TestSwitches_KeepEachEntryAndCountItsTurningsOffAcrossARestart(t *testing.T) {
	for name, isGranted := range map[string]bool{"a granted folder": true, "no folder": false} {
		t.Run(name, func(t *testing.T) {
			path := ""
			if isGranted {
				path = t.TempDir()
			}
			t.Setenv(cache.EnvDataDir, path)
			key := vaultlink.DataKey{Owner: "sample.search", ID: "embeddings"}
			switches := choicefile.New(cache.GetDataDir).GetSwitches()
			for _, isOn := range []bool{true, false, false, true, false} {
				if err := switches.SetSwitch(t.Context(), key, isOn); err != nil {
					t.Fatal(err)
				}
			}

			if isGranted {
				switches = choicefile.New(cache.GetDataDir).GetSwitches()
			}
			got, err := switches.ReadSwitches(t.Context())

			if err != nil || len(got) != 1 || got[key] != (vaultlink.DataSwitch{IsOff: true, Offs: 2}) {
				t.Errorf("ReadSwitches() = %+v, %v, want the entry off after two turnings off", got, err)
			}
		})
	}
}
