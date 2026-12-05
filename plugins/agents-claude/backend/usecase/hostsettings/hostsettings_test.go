package hostsettings

import (
	"sync"
	"testing"
	"time"
)

func TestApplyKeepsTheSettingsTheHostSentBefore(t *testing.T) {
	var s Store
	s.Apply(map[string]string{"executablePath": "/opt/bin/sample-agent", "requestTimeout": "45"})
	s.Apply(map[string]string{"unrelated": "val"})

	got := s.Get()
	if got.ExecutablePath != "/opt/bin/sample-agent" || got.RequestTimeout != 45*time.Second {
		t.Errorf("settings = %+v, want the executable path and 45s", got)
	}
}

func TestSettingsAreReadWhileTheHostSendsThem(t *testing.T) {
	var s Store
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			s.Apply(map[string]string{"readsHooksAndSkills": "true", "requestTimeout": "2"})
		}()
		go func() {
			defer wg.Done()
			_ = s.Get()
		}()
	}
	wg.Wait()

	if got := s.Get(); !got.MayReadHooks || got.RequestTimeout != 2*time.Second {
		t.Errorf("settings = %+v, want hooks read and 2s", got)
	}
}
