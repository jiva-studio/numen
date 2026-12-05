package hostsettings_test

import (
	"sync"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/usecase/hostsettings"
)

func TestASettingAbsentFromTheValuesKeepsItsValue(t *testing.T) {
	var store hostsettings.Store
	store.Configure(map[string]string{"temperature": "0.5"})
	store.Configure(map[string]string{"maxSteps": "7"})

	got := store.Get()
	if got.Temperature == nil || *got.Temperature != 0.5 || got.MaxSteps != 7 {
		t.Errorf("the settings are %+v", got)
	}
}

func TestSettingsAreReadWhileTheHostSendsThem(t *testing.T) {
	var store hostsettings.Store
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			store.Configure(map[string]string{"maxSteps": "3"})
		}()
		go func() {
			defer wg.Done()
			_ = store.Get()
		}()
	}
	wg.Wait()

	if got := store.Get().MaxSteps; got != 3 {
		t.Errorf("max steps = %d, want 3", got)
	}
}
