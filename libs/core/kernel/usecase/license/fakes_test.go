package license_test

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type fakeDeclarations struct {
	plugins []manifest.DiscoveredPlugin
}

func (f *fakeDeclarations) ListPlugins() []manifest.DiscoveredPlugin {
	return f.plugins
}

type fakeKeyStore struct {
	mu   sync.Mutex
	keys map[string]string
}

func newFakeKeyStore() *fakeKeyStore {
	return &fakeKeyStore{keys: make(map[string]string)}
}

func (s *fakeKeyStore) GetKey(_ context.Context, name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	val, ok := s.keys[name]
	if !ok {
		return "", plugindomain.ErrNoKey
	}
	return val, nil
}

func (s *fakeKeyStore) SetKey(_ context.Context, name, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys[name] = key
	return nil
}

func (s *fakeKeyStore) DeleteKey(_ context.Context, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.keys[name]; !ok {
		return plugindomain.ErrNoKey
	}
	delete(s.keys, name)
	return nil
}

type fakeMachine struct {
	fingerprint  string
	instanceName string
}

func (m fakeMachine) GetMachineFingerprint(ctx context.Context) (string, error) {
	return m.fingerprint, nil
}
func (m fakeMachine) GetInstanceName() string { return m.instanceName }

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

type fakeChangeHub struct {
	mu    sync.Mutex
	count int
	ch    chan struct{}
}

func newFakeChangeHub() *fakeChangeHub {
	return &fakeChangeHub{ch: make(chan struct{}, 8)}
}

func (h *fakeChangeHub) NotifyChange(_ context.Context) {
	h.mu.Lock()
	h.count++
	h.mu.Unlock()
	select {
	case h.ch <- struct{}{}:
	default:
	}
}

func (h *fakeChangeHub) Subscribe() (<-chan struct{}, func()) {
	return h.ch, func() {}
}

type fakeValidator struct {
	mu               sync.Mutex
	activateCalls    int
	validateCalls    int
	deactivateErr    error
	activateResult   license.ActivationResult
	activateErr      error
	validateResult   license.ValidationResult
	validateErr      error
	validateStarted  chan struct{}
	validateCanceled chan struct{}
	validateRelease  chan struct{}
	validateExited   chan struct{}
}

func (v *fakeValidator) ListProviderOptions(providers []manifest.LicenseProvider) []license.ProviderOption {
	var out []license.ProviderOption
	for _, p := range providers {
		out = append(out, license.ProviderOption{
			Provider:       p.Provider,
			ProviderName:   p.Provider,
			ProductID:      p.ProductID,
			CheckoutURL:    "https://example.com/buy/" + p.ProductID,
			PaymentMethods: []string{"Cards"},
		})
	}
	return out
}

func (v *fakeValidator) Activate(_ context.Context, _ []manifest.LicenseProvider, _, _ string) (license.ActivationResult, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.activateCalls++
	return v.activateResult, v.activateErr
}

func (v *fakeValidator) Validate(ctx context.Context, _, _, _ string) (license.ValidationResult, error) {
	v.mu.Lock()
	v.validateCalls++
	result, err := v.validateResult, v.validateErr
	started, canceled, release, exited := v.validateStarted, v.validateCanceled, v.validateRelease, v.validateExited
	v.mu.Unlock()
	if exited != nil {
		defer close(exited)
	}
	if started != nil {
		close(started)
	}
	if canceled != nil {
		<-ctx.Done()
		close(canceled)
	}
	if release != nil {
		<-release
	}
	if canceled != nil && err == nil {
		return license.ValidationResult{}, ctx.Err()
	}
	return result, err
}

func (v *fakeValidator) Deactivate(_ context.Context, _, _, _ string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.deactivateErr
}

type fakeCodec struct{}

type fakeRecord struct {
	Key                string    `json:"key"`
	KeyHint            string    `json:"keyHint"`
	Provider           string    `json:"provider"`
	InstanceID         string    `json:"instanceId"`
	InstanceName       string    `json:"instanceName"`
	MachineFingerprint string    `json:"machineFingerprint"`
	Status             string    `json:"status"`
	ExpiresAt          time.Time `json:"expiresAt"`
	VerifiedAt         time.Time `json:"verifiedAt"`
	LastSeenAt         time.Time `json:"lastSeenAt"`
}

func (fakeCodec) EncodeEnvelope(env license.Envelope) (string, error) {
	raw, err := json.Marshal(fakeRecord{
		Key: env.Key, KeyHint: env.KeyHint, Provider: env.Provider, InstanceID: env.InstanceID,
		InstanceName: env.InstanceName, MachineFingerprint: env.MachineFingerprint, Status: string(env.Status),
		ExpiresAt: env.ExpiresAt, VerifiedAt: env.VerifiedAt, LastSeenAt: env.LastSeenAt,
	})
	return string(raw), err
}

func (fakeCodec) DecodeEnvelope(raw string) (license.Envelope, error) {
	var r fakeRecord
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		return license.Envelope{}, err
	}
	return license.Envelope{
		Key: r.Key, KeyHint: r.KeyHint, Provider: r.Provider, InstanceID: r.InstanceID,
		InstanceName: r.InstanceName, MachineFingerprint: r.MachineFingerprint, Status: license.Status(r.Status),
		ExpiresAt: r.ExpiresAt, VerifiedAt: r.VerifiedAt, LastSeenAt: r.LastSeenAt,
	}, nil
}
