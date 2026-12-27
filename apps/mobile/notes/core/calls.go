package core

import (
	"net/http"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/corecalls"
	chatapi "github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	accountapi "github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	computeapi "github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	syncapi "github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	taxonomyapi "github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/api"
)

// windowAccess is what the window reaches: the calls of the core, and the folder its vaults are added in.
type windowAccess struct {
	calls     corecalls.CallSet
	vaultsDir string
}

// listPluginServices lists the services of the plugins the window calls: its own calls, and those of the Taxonomy
// frontend it carries.
func listPluginServices() []string {
	return []string{syncapi.Service, accountapi.Service, computeapi.Service, chatapi.Service, taxonomyapi.Service}
}

func refuseUnlistedCalls(allowed corecalls.CallSet, pluginServices []string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		service, call, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if !allowed[service][call] && !slices.Contains(pluginServices, service) {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}
