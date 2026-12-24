package toolbridge

import (
	"encoding/json"
	"slices"
	"strings"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type librarySelection struct {
	call       *v1.CallToolRequest
	hasHistory bool
}

// selectLibrarySources keeps explicitly requested file kinds and supplies a file-only default
// when chat search is unavailable. The provider receives the original arguments for every other query.
func selectLibrarySources(call *v1.CallToolRequest, canSearch bool) (librarySelection, *v1.CallToolResponse) {
	var filter struct {
		Kinds  []string `json:"kinds"`
		Folder string   `json:"folder"`
	}
	if err := json.Unmarshal(call.GetArguments(), &filter); err != nil {
		return librarySelection{}, rejectLibrarySearch("Invalid library search filters.")
	}
	hasChat := slices.Contains(filter.Kinds, "chat")
	if hasChat && filter.Folder != "" {
		return librarySelection{}, rejectLibrarySearch("Chat search cannot be combined with a folder.")
	}
	if hasChat && !canSearch {
		return librarySelection{}, rejectLibrarySearch("Chat search is disabled or unavailable to this caller.")
	}
	if len(filter.Kinds) > 0 || filter.Folder != "" {
		return librarySelection{call: call, hasHistory: hasChat}, nil
	}
	if canSearch {
		return librarySelection{call: call, hasHistory: true}, nil
	}
	return selectFiles(call)
}

func selectFiles(call *v1.CallToolRequest) (librarySelection, *v1.CallToolResponse) {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(call.GetArguments(), &values); err != nil || values == nil {
		return librarySelection{}, rejectLibrarySearch("Invalid library search filters.")
	}
	for key := range values {
		if strings.EqualFold(key, "kinds") {
			delete(values, key)
		}
	}
	values["kinds"] = json.RawMessage(`["note","file"]`)
	raw, err := json.Marshal(values)
	if err != nil {
		return librarySelection{}, rejectLibrarySearch("Invalid library search filters.")
	}
	files := &v1.CallToolRequest{Name: call.GetName(), Arguments: raw, Context: call.GetContext(), VaultId: call.GetVaultId(), ConnectionId: call.GetConnectionId()}
	return librarySelection{call: files, hasHistory: false}, nil
}

func rejectLibrarySearch(message string) *v1.CallToolResponse {
	return &v1.CallToolResponse{Result: &v1.ToolResult{Text: message, IsError: true}}
}
