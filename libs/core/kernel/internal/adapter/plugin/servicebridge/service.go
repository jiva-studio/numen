package servicebridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// ServiceResolver finds the plugin that serves a service to the windows.
type ServiceResolver interface {
	// ResolveService returns the enabled plugin with the lowest id among those that serve the service
	// to the windows, and false where none does.
	ResolveService(service string) (manifest.DiscoveredPlugin, bool)
}

// Plugins lists the installed plugins and reads their manifests.
type Plugins interface {
	GetPlugin(id string) (manifest.DiscoveredPlugin, bool)
	GetPluginInfos() []plugin.Info
}

// Starter starts the plugins whose services the proxy forwards to. EnsureRunning takes a plugin for a call that must
// not start it, and reports whether the lease it took is a question lease.
type Starter interface {
	bridge.Activator
	EnsureRunning(ctx context.Context, pluginID string, holder plugin.Holder) (transport.Endpoint, bool, error)
}

// Proxy forwards the calls a window receives for the services a plugin serves, with the
// token by which the plugin identifies the host. It holds a reference on the plugin from the first byte of a
// call to the last, so a stream cannot outlive its plugin.
type Proxy struct {
	activator   Starter
	plugins     Plugins
	services    ServiceResolver
	handleError func(error)
}

// SetErrorHandler sets the callback that receives errors the proxy meets after a response has begun.
// It must be called before the proxy serves.
func (p *Proxy) SetErrorHandler(handler func(error)) {
	p.handleError = handler
}

func (p *Proxy) reportError(err error) {
	if err != nil && p.handleError != nil {
		p.handleError(err)
	}
}

func (p *Proxy) closeResponse(res *http.Response) {
	if err := res.Body.Close(); err != nil {
		p.reportError(fmt.Errorf("close plugin response: %w", err))
	}
}

func (p *Proxy) releasePlugin(lease *bridge.Lease) {
	if err := lease.Close(); err != nil {
		p.reportError(fmt.Errorf("release plugin %s: %w", lease.PluginID, err))
	}
}

// Open makes the proxy for the plugins that activator starts. It starts none.
func Open(activator Starter, services ServiceResolver, plugins Plugins) *Proxy {
	return &Proxy{activator: activator, services: services, plugins: plugins}
}

// GetService is the service a request path names: the first segment of /Service/Method.
func GetService(urlPath string) string {
	service, _, _ := strings.Cut(strings.TrimPrefix(urlPath, "/"), "/")
	return service
}

// CanServe reports whether an enabled plugin serves the service the path names.
func (p *Proxy) CanServe(urlPath string) bool {
	svc := GetService(urlPath)
	if svc == "" {
		return false
	}
	_, found := p.services.ResolveService(svc)
	return found
}

func getHopHeaders() []string {
	return []string{
		"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization",
		"Te", "Trailer", "Transfer-Encoding", "Upgrade",
	}
}

// ServeHTTP forwards the call to the plugin that serves its service.
func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	found, serves := p.services.ResolveService(GetService(r.URL.Path))
	if !serves {
		p.reportError(writeConnectError(w, http.StatusNotFound, connect.CodeNotFound.String(), "no plugin serves this service"))
		return
	}
	holder := plugin.GetHolder(plugin.WithAskingPlugin(r.Context(), found.Manifest.ID), plugin.Purpose{Text: plugin.GetCallTitle(r.URL.Path)})
	endpoint, isQuestion, err := p.start(r, found.Manifest.ID, holder)
	if err != nil {
		code := getActivationCode(err)
		p.reportError(writeConnectError(w, http.StatusServiceUnavailable, code, bridge.ConvertActivationError(found.Manifest.ID, err).Error()))
		return
	}
	lease := &bridge.Lease{Host: p.activator, PluginID: found.Manifest.ID, Token: endpoint.Token, Holder: holder, IsQuestion: isQuestion}
	defer p.releasePlugin(lease)

	out, err := http.NewRequestWithContext(r.Context(), r.Method, transport.GetBaseURL(endpoint)+r.URL.RequestURI(), r.Body)
	if err != nil {
		p.reportError(writeConnectError(w, http.StatusBadRequest, connect.CodeInvalidArgument.String(), err.Error()))
		return
	}
	copyHeaders(out.Header, r.Header)
	out.Header.Del("Authorization")
	out.Header.Del("Origin")
	out.Header.Del(StartPluginHeader)
	out.Header.Set("Authorization", "Bearer "+endpoint.Token)
	out.ContentLength = r.ContentLength

	res, err := transport.GetClient(p.activator, endpoint).Do(out)
	if err != nil {
		p.reportError(writeConnectError(w, http.StatusBadGateway, connect.CodeUnavailable.String(), err.Error()))
		return
	}
	defer p.closeResponse(res)
	copyHeaders(w.Header(), res.Header)
	w.WriteHeader(res.StatusCode)
	p.reportError(streamBody(w, res.Body))
}

// StartPluginHeader is the header of a window call that must not start the plugin: with the value StartPluginNever,
// a plugin whose process does not run answers the code NotStartedCode, and the header is not forwarded.
const StartPluginHeader = "Numen-Start-Plugin"

// StartPluginNever is the value of StartPluginHeader for a call that must not start the plugin.
const StartPluginNever = "never"

func (p *Proxy) start(r *http.Request, pluginID string, holder plugin.Holder) (transport.Endpoint, bool, error) {
	if r.Header.Get(StartPluginHeader) == StartPluginNever {
		return p.activator.EnsureRunning(r.Context(), pluginID, holder)
	}
	endpoint, err := p.activator.EnsureActive(r.Context(), pluginID, holder)
	return endpoint, false, err
}

func copyHeaders(to, from http.Header) {
	for name, values := range from {
		to[name] = append([]string(nil), values...)
	}
	for _, name := range getHopHeaders() {
		to.Del(name)
	}
}

func streamBody(w http.ResponseWriter, body io.Reader) error {
	flusher := http.NewResponseController(w)
	buf := make([]byte, 32*1024)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return fmt.Errorf("write response: %w", werr)
			}
			if ferr := flusher.Flush(); ferr != nil {
				return fmt.Errorf("flush response: %w", ferr)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read plugin response: %w", err)
		}
	}
}

func writeConnectError(w http.ResponseWriter, status int, code, message string) error {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]string{"code": code, "message": message}); err != nil {
		return fmt.Errorf("write error response: %w", err)
	}
	return nil
}

// RequirementUnmetCode is the code of the failure a call gets while the plugin it is for does not start because a
// condition its manifest requires does not hold.
const RequirementUnmetCode = "requirement_unmet"

// NotStartedCode is the code of the failure a call that must not start the plugin gets while its process does not run.
const NotStartedCode = "not_started"

func getActivationCode(err error) string {
	var unavailable *plugin.UnavailableError
	switch {
	case errors.Is(err, context.Canceled):
		return connect.CodeCanceled.String()
	case errors.As(err, &unavailable) && unavailable.Reason == plugin.RequirementUnmet:
		return RequirementUnmetCode
	case errors.As(err, &unavailable) && unavailable.Reason == plugin.NotStarted:
		return NotStartedCode
	}
	return connect.CodeUnavailable.String()
}
