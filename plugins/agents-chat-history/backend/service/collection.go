package service

import (
	"encoding/json"
	"net/http"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/collection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/wire/chatwire"
)

const maxLocators = 64

func (h *histories) readSources(w http.ResponseWriter, r *http.Request) {
	var req collection.ReadRequest
	body := http.MaxBytesReader(w, r.Body, 64*1024)
	if err := json.NewDecoder(body).Decode(&req); err != nil || len(req.Locators) == 0 || len(req.Locators) > maxLocators {
		http.Error(w, "invalid batch", http.StatusBadRequest)
		return
	}
	if id := host.GetRequestVault(r.Header); id == "" || string(id) != req.VaultID {
		http.Error(w, "invalid vault", http.StatusForbidden)
		return
	}
	preference := h.vaults.GetSearchPreference()
	sources := make([]collection.Source, len(req.Locators))
	for i, locator := range req.Locators {
		value, ok := chatwire.ReadLocator(locator)
		if !ok {
			http.Error(w, "invalid locator", http.StatusBadRequest)
			return
		}
		source, err := h.vaults.ReadSource(r.Context(), req.VaultID, value)
		if err != nil {
			http.Error(w, "unavailable source", http.StatusPreconditionFailed)
			return
		}
		sources[i] = chatwire.WriteSource(source)
	}
	if !h.vaults.CanPublish(preference) || r.Context().Err() != nil {
		http.Error(w, "search disabled", http.StatusPreconditionFailed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(collection.ReadResponse{Sources: sources}); err != nil {
		return
	}
}
