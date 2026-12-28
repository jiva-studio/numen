package service

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server/servertest"
)

func TestTheMountedPluginServesTheModelItsConfigureNames(t *testing.T) {
	setEmptyModelDir(t)
	handler := newMountedHandler(t, map[string]string{hostcall.PluginTokenEnv: linkedToken})
	web := httptest.NewServer(handler)
	defer web.Close()

	if err := servertest.NewLifecycleClient(web.Client(), web.URL, linkedToken).Configure(t.Context(),
		map[string]string{"source": "local", "model": "Xenova/bge-m3"}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	info := getModel(t, web)

	if info.Name != "Xenova/bge-m3" || info.Width != 1024 {
		t.Errorf("model = %s at %d, want Xenova/bge-m3 at 1024", info.Name, info.Width)
	}
}

func newMountedHandler(t *testing.T, vars map[string]string) http.Handler {
	t.Helper()
	for name, value := range vars {
		t.Setenv(name, value)
	}
	handler, err := servertest.NewHandler(vars, Mount)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return handler
}

func setEmptyModelDir(t *testing.T) {
	t.Helper()
	// An empty folder makes the load Configure starts fail at once instead of downloading.
	t.Setenv("NUMEN_EMBEDDING_DIR", t.TempDir())
}

// linkedToken is the token the host gives the plugin it links in.
const linkedToken = "linked-token"

// servedModel is the part of the answer of DescribeSearchSource the tests read.
type servedModel struct {
	Name  string `json:"name"`
	Width int32  `json:"width"`
}

func getModel(t *testing.T, web *httptest.Server) servedModel {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, web.URL+"/numen.v1.SearchSourceService/DescribeSearchSource", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+linkedToken)
	res, err := web.Client().Do(req)
	if err != nil {
		t.Fatalf("DescribeSearchSource: %v", err)
	}
	t.Cleanup(func() {
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
	})
	var info servedModel
	if res.StatusCode != http.StatusOK {
		t.Fatalf("DescribeSearchSource answered %s", res.Status)
	}
	if err := json.NewDecoder(res.Body).Decode(&info); err != nil {
		t.Fatalf("DescribeSearchSource: %v", err)
	}
	return info
}

func describeStatus(t *testing.T, web *httptest.Server) int {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, web.URL+"/numen.v1.SearchSourceService/DescribeSearchSource", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+linkedToken)
	res, err := web.Client().Do(req)
	if err != nil {
		t.Fatalf("DescribeSearchSource: %v", err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return res.StatusCode
}

// A local model the plugin has no profile for is reported to the host as the source item, with the
// settings of the source as its fix, and the item is cleared once a model it knows answers.
func TestAMissingLocalModelIsReportedAsTheSourceItemUntilAKnownModelAnswers(t *testing.T) {
	setEmptyModelDir(t)
	hostHealth := healthtest.NewHost(t)
	handler := newMountedHandler(t, hostHealth.BuildVars(linkedToken))
	web := httptest.NewServer(handler)
	defer web.Close()
	lifecycle := servertest.NewLifecycleClient(web.Client(), web.URL, linkedToken)

	if err := lifecycle.Configure(t.Context(), map[string]string{"source": "local", "model": "Example/no-such-model"}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if status := describeStatus(t, web); status == http.StatusOK {
		t.Fatal("a model without a profile was described")
	}
	items := hostHealth.List()
	if len(items) != 1 || items[0].Key != "source" || items[0].Severity != health.Error || items[0].Text != "health.noProfile" {
		t.Fatalf("items = %+v, want one error item of the missing profile under source", items)
	}
	if params := items[0].Params; params["model"] != "Example/no-such-model" || params["folder"] == "" || !strings.Contains(params["models"], "Xenova/bge-m3") {
		t.Errorf("params = %v, want the model, the folder and the known models", params)
	}
	if action := items[0].Action; action == nil || action.Command != "app:settings.open" || action.Values["setting"] != "source" {
		t.Fatalf("action = %+v, want the settings of the source", items[0].Action)
	}

	if err := lifecycle.Configure(t.Context(), map[string]string{"source": "local", "model": "Xenova/bge-m3"}); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if status := describeStatus(t, web); status != http.StatusOK {
		t.Fatalf("DescribeSearchSource answered %d for a known model", status)
	}
	if items := hostHealth.List(); len(items) != 0 {
		t.Errorf("items = %+v after a known model answered, want none", items)
	}
}
