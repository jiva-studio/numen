package delivery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
	"strconv"
	"strings"
	"sync"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Profile holds what the plugins are configured with besides their own settings: the limits of the performance
// profile and the chosen providers. The zero value holds neither.
type Profile struct {
	mu          sync.RWMutex
	performance plugindomain.Performance
	providers   settingsdomain.ProviderSettings
}

// SetPerformance records the limits and reports whether they changed.
func (p *Profile) SetPerformance(performance plugindomain.Performance) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	isChanged := p.performance != performance
	p.performance = performance
	return isChanged
}

// SetProviders records the chosen providers and returns a test of whether a plugin is given other values than before.
func (p *Profile) SetProviders(providers settingsdomain.ProviderSettings) func(manifest.Manifest) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	previous := p.providers
	p.providers = providers
	return func(declared manifest.Manifest) bool {
		operations := listServedOperations(declared)
		return !reflect.DeepEqual(previous.GetPluginValues(operations), providers.GetPluginValues(operations))
	}
}

// GetPerformance returns the limits. Threads are zero for a compute without threads, and Provider is empty without a
// declared accelerator.
func (p *Profile) GetPerformance(compute *manifest.Compute) plugindomain.Performance {
	p.mu.RLock()
	defer p.mu.RUnlock()
	performance := p.performance
	if compute != nil && !compute.Threads {
		performance.Threads = 0
	}
	if compute == nil || !compute.Accelerator {
		performance.Provider = ""
	}
	return performance
}

// GetProviderValues returns the settings of the chosen providers for the operations the plugin serves.
func (p *Profile) GetProviderValues(declared manifest.Manifest) map[string]any {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.providers.GetPluginValues(listServedOperations(declared))
}

// GetRevision returns a digest of the configuration of the plugin: the version of its code, its settings and what the
// profile gives it.
func (p *Profile) GetRevision(version string, settings map[string]any, declared manifest.Manifest) string {
	values := maps.Clone(settings)
	if values == nil {
		values = map[string]any{}
	}
	maps.Copy(values, p.GetProviderValues(declared))
	encoded, err := json.Marshal(values)
	if err != nil {
		return ""
	}
	performance := p.GetPerformance(declared.Compute)
	parts := []string{
		version, string(encoded),
		performance.Profile, performance.Provider, strconv.Itoa(performance.Threads), strconv.Itoa(performance.Nice),
	}
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(digest[:])
}

func listServedOperations(declared manifest.Manifest) []string {
	var operations []string
	for _, one := range declared.Contributes.ConnectionTypes {
		operations = append(operations, one.Operations...)
	}
	return operations
}
