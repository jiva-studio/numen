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

	if got := s.ExecutablePath(); got != "/opt/bin/sample-agent" {
		t.Errorf("executable path = %q, want /opt/bin/sample-agent", got)
	}
	if got := s.RequestTimeout(); got != 45*time.Second {
		t.Errorf("request timeout = %v, want 45s", got)
	}
}

func TestSettingsAreReadWhileTheHostSendsThem(t *testing.T) {
	var s Store
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			s.Apply(map[string]string{"executablePath": "/opt/bin/sample-agent", "requestTimeout": "2"})
		}()
		go func() {
			defer wg.Done()
			_, _ = s.ExecutablePath(), s.RequestTimeout()
		}()
	}
	wg.Wait()

	if got := s.RequestTimeout(); got != 2*time.Second {
		t.Errorf("request timeout = %v, want 2s", got)
	}
}
