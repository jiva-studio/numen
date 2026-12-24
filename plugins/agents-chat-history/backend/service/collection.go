package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/collection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

const maxLocators = 64

func (h *histories) readFragments(w http.ResponseWriter, r *http.Request) {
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
	texts := make([]string, len(req.Locators))
	for i, locator := range req.Locators {
		value, ok := readLocator(locator)
		if !ok {
			http.Error(w, "invalid locator", http.StatusBadRequest)
			return
		}
		text, err := h.vaults.ReadFragment(r.Context(), req.VaultID, value)
		if err != nil {
			http.Error(w, "unavailable passage", http.StatusPreconditionFailed)
			return
		}
		texts[i] = text
	}
	if !h.vaults.CanPublish(preference) || r.Context().Err() != nil {
		http.Error(w, "search disabled", http.StatusPreconditionFailed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(collection.ReadResponse{Texts: texts}); err != nil {
		return
	}
}

func readLocator(value collection.Locator) (ports.Locator, bool) {
	var hash [sha256.Size]byte
	if len(value.Hash) != hex.EncodedLen(len(hash)) {
		return ports.Locator{}, false
	}
	if _, err := hex.Decode(hash[:], []byte(value.Hash)); err != nil || hex.EncodeToString(hash[:]) != value.Hash {
		return ports.Locator{}, false
	}
	return ports.Locator{ChatID: value.ChatID, Selector: value.Selector, Generation: value.Generation,
		Revision: value.Revision, Start: value.Start, Length: value.Length, Hash: hash}, true
}
