package hostendpoint

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"
)

// noPlugins is a host with no plugin enabled, whose commands an action could name.
type noPlugins struct{}

func (noPlugins) GetPlugin(string) (manifest.DiscoveredPlugin, bool) {
	return manifest.DiscoveredPlugin{}, false
}

func newHealthClient(t *testing.T, items *supervision.HealthList, token string) numenv1connect.PluginHealthServiceClient {
	t.Helper()
	callers := newCallers().asCallers()
	callers.Health = HealthUseCases{Report: pluginhealth.NewReport(items, noPlugins{}), Clear: pluginhealth.NewClear(items)}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewPluginHealthServiceHandler(&healthEndpoint{endpoint: &Endpoint{callers: callers}}))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewPluginHealthServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

// A plugin reports and clears items of its own: the token names the plugin, whatever the request says.
func TestAPluginReportsAndClearsItsOwnItems(t *testing.T) {
	items := supervision.NewHealthList()
	client := newHealthClient(t, items, "token-a")

	_, err := client.ReportHealth(t.Context(), connect.NewRequest(&v1.ReportHealthRequest{Item: &v1.HealthItem{
		PluginId: "md.numen.b", Key: "connection", Severity: v1.HealthSeverity_HEALTH_SEVERITY_ERROR, Text: "Choose a connection",
		Action: &v1.HealthAction{Command: "app:settings.open", Values: map[string]string{"plugin": "md.numen.b", "setting": "source"}},
	}}))
	if err != nil {
		t.Fatal(err)
	}
	list := items.ListItems()
	if len(list) != 1 || list[0].PluginID != "md.numen.a" || list[0].Action.Values["plugin"] != "md.numen.a" {
		t.Fatalf("items = %+v, want the item of the calling plugin opening its own settings", list)
	}

	if _, err := client.ClearHealth(t.Context(), connect.NewRequest(&v1.ClearHealthRequest{PluginId: "md.numen.b", Key: "connection"})); err != nil {
		t.Fatal(err)
	}
	if list := items.ListItems(); len(list) != 0 {
		t.Errorf("items after the clear = %+v, want none", list)
	}
}

func TestAnItemTheCoreRefusesIsAnInvalidArgument(t *testing.T) {
	client := newHealthClient(t, supervision.NewHealthList(), "token-a")

	_, err := client.ReportHealth(t.Context(), connect.NewRequest(&v1.ReportHealthRequest{Item: &v1.HealthItem{
		Key: "connection", Severity: v1.HealthSeverity_HEALTH_SEVERITY_ERROR, Text: "Choose a connection",
		Action: &v1.HealthAction{Command: "md.numen.b:rows.edit"},
	}}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Errorf("report = %v, want %v", err, connect.CodeInvalidArgument)
	}
}

func TestHealthServiceWithoutStorage(t *testing.T) {
	endpoint := &healthEndpoint{endpoint: &Endpoint{callers: newCallers().asCallers()}}
	_, report := endpoint.ReportHealth(t.Context(), authorizeAsA(connect.NewRequest(&v1.ReportHealthRequest{})))
	_, clearErr := endpoint.ClearHealth(t.Context(), authorizeAsA(connect.NewRequest(&v1.ClearHealthRequest{})))
	checkHostCodes(t, connect.CodeUnavailable, map[string]error{"report": report, "clear": clearErr})
}

func TestClearHealthRequiresTokenAndValidKey(t *testing.T) {
	client := newHealthClient(t, supervision.NewHealthList(), "token-unknown")
	_, auth := client.ClearHealth(t.Context(), connect.NewRequest(&v1.ClearHealthRequest{Key: "connection"}))
	if connect.CodeOf(auth) != connect.CodeUnauthenticated {
		t.Errorf("unknown token: %v, want unauthenticated", auth)
	}
	client = newHealthClient(t, supervision.NewHealthList(), "token-a")
	_, invalid := client.ClearHealth(t.Context(), connect.NewRequest(&v1.ClearHealthRequest{}))
	if connect.CodeOf(invalid) != connect.CodeInvalidArgument {
		t.Errorf("empty key: %v, want invalid argument", invalid)
	}
}

func TestAnUnknownTokenReportsNothing(t *testing.T) {
	items := supervision.NewHealthList()
	client := newHealthClient(t, items, "token-of-nobody")

	_, err := client.ReportHealth(t.Context(), connect.NewRequest(&v1.ReportHealthRequest{Item: &v1.HealthItem{
		Key: "connection", Severity: v1.HealthSeverity_HEALTH_SEVERITY_ERROR, Text: "Choose a connection",
	}}))
	if connect.CodeOf(err) != connect.CodeUnauthenticated || len(items.ListItems()) != 0 {
		t.Errorf("report = %v with items %+v, want it unauthenticated", err, items.ListItems())
	}
}
