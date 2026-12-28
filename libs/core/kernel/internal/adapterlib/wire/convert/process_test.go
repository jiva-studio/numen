package convert

import (
	"testing"
	"time"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func TestAPluginProcessIsSentWithItsTimesInMillisecondsAndNoStopWhileItIsHeld(t *testing.T) {
	start := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	got := DescribePluginProcesses([]plugin.ProcessStatus{
		{
			Process: plugin.Process{PluginID: "org.example.maps", StartTime: start, LastUseTime: start.Add(time.Second), LeaseCount: 2, Holders: []plugin.Holder{
				{Who: "Maps", Why: "task.draw", Params: map[string]string{"file": "alps.png"}},
			}},
			PluginName: "Maps", Health: plugin.HealthWarning, HealthText: "The tiles are old", Params: map[string]string{"region": "Alps"},
		},
		{Process: plugin.Process{PluginID: "org.example.atlas", StartTime: start, LastUseTime: start, IdleStopTime: start.Add(3 * time.Minute)}, Health: plugin.HealthOK},
	})

	if len(got) != 2 {
		t.Fatalf("got %d processes, want 2", len(got))
	}
	maps, atlas := got[0], got[1]
	if maps.GetStartTimeUnixMs() != start.UnixMilli() || maps.GetLastUseTimeUnixMs() != start.UnixMilli()+1000 || maps.GetLeaseCount() != 2 {
		t.Errorf("maps = %v", maps)
	}
	if maps.GetIdleStopTimeUnixMs() != 0 || maps.GetHealth() != v1.HealthSeverity_HEALTH_SEVERITY_WARNING || maps.GetHealthText() != "The tiles are old" {
		t.Errorf("maps = %v", maps)
	}
	if maps.GetParams()["region"] != "Alps" || len(atlas.GetParams()) != 0 {
		t.Errorf("the params are %v and %v, want the region of maps alone", maps.GetParams(), atlas.GetParams())
	}
	if holders := maps.GetHolders(); len(holders) != 1 || holders[0].GetReason() != "task.draw" || holders[0].GetParams()["file"] != "alps.png" {
		t.Errorf("the holders are %v, want the task with its file", holders)
	}
	if atlas.GetIdleStopTimeUnixMs() != start.Add(3*time.Minute).UnixMilli() || atlas.GetHealth() != v1.HealthSeverity_HEALTH_SEVERITY_OK {
		t.Errorf("atlas = %v", atlas)
	}
}
