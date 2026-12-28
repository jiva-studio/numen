package settings

import "strings"

// ProviderName is the name of the setting of the application that holds the id of the plugin the person chose for the
// operations of a contract: `speech.provider` for the operations `speech.…`.
const ProviderName = "provider"

// ProviderSettings are the sections of the application that choose a provider, by the contract each is named after:
// the value in force of every setting of the section by its name, without the settings that hold none.
type ProviderSettings map[string]map[string]any

// GetProvider returns the id of the plugin chosen for the operation, empty where the application has no choice for its
// contract.
func (s ProviderSettings) GetProvider(operation string) string {
	if provider, isText := s[GetContract(operation)][ProviderName].(string); isText {
		return provider
	}
	return ""
}

// GetPluginValues returns what a plugin that serves the operations is configured with: each setting of the sections of
// their contracts, by its path from the owner app joined with dots.
func (s ProviderSettings) GetPluginValues(operations []string) map[string]any {
	values := map[string]any{}
	for _, operation := range operations {
		contract := GetContract(operation)
		for name, value := range s[contract] {
			values[strings.Join([]string{AppOwner, contract, name}, ".")] = value
		}
	}
	return values
}

// GetContract returns the part of the name of the operation before the first dot.
func GetContract(operation string) string {
	contract, _, _ := strings.Cut(operation, ".")
	return contract
}
