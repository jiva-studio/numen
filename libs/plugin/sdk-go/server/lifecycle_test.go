package server

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestSetUpdateConfig_CallsTheUpdaterWithTheConfiguredValues(t *testing.T) {
	life := NewLifecycleServer(make(chan struct{}))
	var updated map[string]string
	life.SetUpdateConfig(func(values map[string]string) { updated = values })

	if ok, err := life.ApplyConfig(t.Context(), map[string]string{"foo": "bar"}); err != nil || !ok {
		t.Fatalf("ApplyConfig = %v, %v, want true, nil", ok, err)
	}

	if updated["foo"] != "bar" {
		t.Errorf("updated[foo] = %q, want bar", updated["foo"])
	}
}

func TestApplyConfig_KeepsTheValuesOfEarlierCalls(t *testing.T) {
	life := NewLifecycleServer(make(chan struct{}))

	for _, values := range []map[string]string{{"k1": "v1"}, {"k2": "v2"}} {
		if ok, err := life.ApplyConfig(t.Context(), values); err != nil || !ok {
			t.Fatalf("ApplyConfig = %v, %v, want true, nil", ok, err)
		}
	}

	if value, ok := life.GetConfig("k1"); !ok || value != "v1" {
		t.Errorf("GetConfig(k1) = %q, %v, want v1", value, ok)
	}
}

func TestApplyConfig_WorksOnTheZeroLifecycleServer(t *testing.T) {
	var life LifecycleServer

	if ok, err := life.ApplyConfig(t.Context(), map[string]string{"z": "1"}); err != nil || !ok {
		t.Fatalf("ApplyConfig = %v, %v, want true, nil", ok, err)
	}

	if value, ok := life.GetConfig("z"); !ok || value != "1" {
		t.Errorf("GetConfig(z) = %q, %v, want 1", value, ok)
	}
}

func TestConfigure_ReturnsTheErrorOfTheCallback(t *testing.T) {
	want := errors.New("bad config")
	life := NewLifecycleServer(make(chan struct{}))
	life.SetConfigure(func(context.Context, map[string]string) error { return want })

	if ok, err := life.ApplyConfig(t.Context(), map[string]string{"k3": "v3"}); ok || !errors.Is(err, want) {
		t.Errorf("ApplyConfig = %v, %v, want false, %v", ok, err, want)
	}
	if _, err := (lifecycleHandler{state: life}).Configure(t.Context(), connect.NewRequest(&v1.ConfigureRequest{})); !errors.Is(err, want) {
		t.Errorf("Configure = %v, want %v", err, want)
	}
}

func TestShutdown_ReturnsTheErrorOfTheHook(t *testing.T) {
	want := errors.New("shutdown hook error")
	life := NewLifecycleServer(make(chan struct{}), WithLifecycleShutdown(func() error { return want }))

	if ok, err := life.RequestShutdown(t.Context()); ok || !errors.Is(err, want) {
		t.Errorf("RequestShutdown = %v, %v, want false, %v", ok, err, want)
	}
	if _, err := (lifecycleHandler{state: life}).Shutdown(t.Context(), connect.NewRequest(&v1.ShutdownRequest{})); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("Shutdown = %v, want CodeInternal", err)
	}
}
