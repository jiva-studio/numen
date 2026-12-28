package health_test

import (
	"maps"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
)

func TestAReportedItemReachesTheHostAndAClearRemovesIt(t *testing.T) {
	if health.Warning != 1 || health.Error != 2 {
		t.Fatalf("severities = %d, %d, want 1, 2", health.Warning, health.Error)
	}
	host := healthtest.NewHost(t)
	client := host.NewEnvClient(t, "token-of-the-plugin")

	err := client.Report(t.Context(), health.Item{
		Key: "connection", Severity: health.Error, Text: "Choose a connection", Detail: "No row is set.", Action: health.OpenSettings("source"),
	})
	if err != nil {
		t.Fatal(err)
	}
	items := host.List()
	if len(items) != 1 || items[0].Key != "connection" || items[0].Severity != health.Error || items[0].Text != "Choose a connection" || items[0].Detail != "No row is set." {
		t.Fatalf("items = %+v", items)
	}
	if action := items[0].Action; action == nil || action.Command != "app:settings.open" || action.Values["setting"] != "source" {
		t.Fatalf("action = %+v, want the settings at the setting source", items[0].Action)
	}

	if err := client.Report(t.Context(), health.Item{Key: "connection", Severity: health.Warning, Text: "Degraded"}); err != nil {
		t.Fatal(err)
	}
	if items := host.List(); len(items) != 1 || items[0].Severity != health.Warning {
		t.Fatalf("warning items = %+v", items)
	}

	if err := client.Clear(t.Context(), "connection"); err != nil {
		t.Fatal(err)
	}
	if items := host.List(); len(items) != 0 {
		t.Errorf("items after the clear = %+v", items)
	}
}

func TestOpenSettingsWithoutASettingOpensThePlugin(t *testing.T) {
	action := health.OpenSettings("")
	if action.Command != "app:settings.open" || len(action.Values) != 0 {
		t.Errorf("action = %+v, want the settings of the plugin with no setting", action)
	}
}

func TestEnablePluginNamesThePluginAndTheTitle(t *testing.T) {
	action := health.EnablePlugin("org.example.atlas", "Enable Atlas")
	if action.Command != "app:plugin.enable" || action.Values["plugin"] != "org.example.atlas" || action.Title != "Enable Atlas" {
		t.Errorf("action = %+v, want the enabling of the plugin under the title", action)
	}
}

func TestAReportedItemCarriesItsParams(t *testing.T) {
	host := healthtest.NewHost(t)
	params := map[string]string{"vault": "Herbarium", "count": "3"}

	err := host.NewEnvClient(t, "token-of-the-plugin").Report(t.Context(), health.Item{
		Key: "upload", Severity: health.Error, Text: "health.upload", Detail: "health.upload.detail", Params: params,
	})

	if err != nil {
		t.Fatal(err)
	}
	if items := host.List(); len(items) != 1 || !maps.Equal(items[0].Params, params) {
		t.Errorf("items = %+v, want one with the params %v", items, params)
	}
}
