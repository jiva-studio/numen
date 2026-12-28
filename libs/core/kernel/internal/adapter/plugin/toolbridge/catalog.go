package toolbridge

import (
	"context"
	"io"
	"slices"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// Catalog lists and calls the tools of the plugins for a plugin that reaches them through the host.
type Catalog struct {
	plugins plugins
	clock   machineport.Clock
	out     io.Writer
}

// NewCatalog is the tools the plugins of the host offer, each started by activator. The answers of the
// plugins are kept as listings says. Each call is written to out as one JSON line, timed by clock; a failed write is
// dropped, as there is nowhere else to report it.
func NewCatalog(activator bridge.Activator, host Host, listings Listings, clock machineport.Clock, out io.Writer) *Catalog {
	catalog := &Catalog{
		plugins: plugins{activator: activator, host: host, listings: newListingCache(listings)}, clock: clock, out: out,
	}
	if listings.Identity != nil {
		listings.Identity.OnChange(catalog.DropListings)
	}
	return catalog
}

// ListTools lists the tools the caller is allowed: those the other plugins offer, for which the
// caller has the effect permission and all required permissions. The tools of one plugin are
// listed together, in the order of plugin ids. A name two plugins offer is listed once, from the plugin
// of the first id, the one CallTool runs.
func (c *Catalog) ListTools(ctx context.Context, callerID string) []*v1.PluginTool {
	allowed := c.listAllowedTools(ctx, callerID)
	specs := make([]*v1.PluginTool, 0, len(allowed))
	for _, one := range allowed {
		specs = append(specs, one.spec)
	}
	return specs
}

// CallTool runs the call on the plugin that lists the tool, with the context and in the vault the
// call carries. The tool is found in the kept listings, so only the plugins not listed yet and the
// one that runs the tool are started. A tool the caller is not allowed is answered as unknown.
func (c *Catalog) CallTool(ctx context.Context, callerID string, call *v1.CallToolRequest) (*v1.CallToolResponse, error) {
	started := c.clock.Now()
	record := callRecord{started: started, callerID: callerID, call: call}
	allowed := c.listAllowedTools(ctx, callerID)
	index := slices.IndexFunc(allowed, func(one tool) bool { return one.spec.GetName() == call.GetName() })
	if index < 0 {
		record.response = &v1.CallToolResponse{Error: v1.ErrorCode_ERROR_CODE_NOT_FOUND}
	} else {
		selected := allowed[index]
		record.pluginID = selected.pluginID
		record.response, record.err = c.plugins.callTool(ctx, selected, call)
		if record.err == nil && !isAllowedTool(c.plugins.getPermissions(callerID), selected.spec) {
			record.response = &v1.CallToolResponse{Error: v1.ErrorCode_ERROR_CODE_NOT_FOUND}
		}
	}
	record.duration = c.clock.Now().Sub(started)
	writeCall(c.out, record)
	return record.response, record.err
}

func (c *Catalog) listAllowedTools(ctx context.Context, callerID string) []tool {
	permissions := c.plugins.getPermissions(callerID)
	all := c.plugins.listTools(ctx, callerID)
	allowed := make([]tool, 0, len(all))
	for _, one := range all {
		if isAllowedTool(permissions, one.spec) {
			allowed = append(allowed, one)
		}
	}
	return allowed
}

func isAllowedTool(permissions []string, spec *v1.PluginTool) bool {
	return hasPermission(permissions, spec.GetEffect()) && hasAll(permissions, spec.GetRequires())
}

func hasAll(permissions, required []string) bool {
	for _, one := range required {
		if !slices.Contains(permissions, one) {
			return false
		}
	}
	return true
}

// DropListing forgets the tools the plugin listed, so the next listing asks the plugin again; a listing the plugin
// answers meanwhile is not kept.
func (c *Catalog) DropListing(pluginID string) {
	c.plugins.listings.drop(pluginID)
}

// DropListings forgets the tools every plugin listed, as DropListing does for one.
func (c *Catalog) DropListings() {
	for _, info := range c.plugins.host.GetPluginInfos() {
		if slices.Contains(info.Capabilities, bridge.CapabilityTools) {
			c.DropListing(info.ID)
		}
	}
}
