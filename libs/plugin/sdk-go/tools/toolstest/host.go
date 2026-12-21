package toolstest

import (
	"context"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// Host serves HostToolService on a loopback port for as long as the test runs and counts the reports that the tools
// of the plugin changed.
type Host struct {
	port    string
	service *hostService
}

type hostService struct {
	mu      sync.Mutex
	reports int
}

// NewHost starts the host and stops it when the test ends.
func NewHost(t *testing.T) *Host {
	t.Helper()
	host := &Host{service: &hostService{}}
	_, handler := numenv1connect.NewHostToolServiceHandler(host.service)
	served := httptest.NewServer(handler)
	t.Cleanup(served.Close)
	address, err := url.Parse(served.URL)
	if err != nil {
		t.Fatal(err)
	}
	host.port = address.Port()
	return host
}

// BuildVars returns the variables a host gives a plugin it links in, naming this host and the token.
func (h *Host) BuildVars(token string) map[string]string {
	return map[string]string{hostcall.HostPortEnv: h.port, hostcall.PluginTokenEnv: token}
}

// CountReports returns how many times the plugin reported that its tools changed.
func (h *Host) CountReports() int {
	h.service.mu.Lock()
	defer h.service.mu.Unlock()
	return h.service.reports
}

// ReportToolsChanged counts the report.
func (s *hostService) ReportToolsChanged(
	context.Context, *connect.Request[v1.ReportToolsChangedRequest],
) (*connect.Response[v1.ReportToolsChangedResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reports++
	return connect.NewResponse(&v1.ReportToolsChangedResponse{}), nil
}
