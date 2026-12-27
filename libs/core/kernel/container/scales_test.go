package container_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

func TestNewCheckInterfaceScaleRejectsAScaleOutsideItsBounds(t *testing.T) {
	t.Parallel()
	if err := container.NewCheckInterfaceScale().Execute("-interface-scale", 1.25); err != nil {
		t.Errorf("CheckInterfaceScale(1.25) = %v, want nil", err)
	}
	err := container.NewCheckInterfaceScale().Execute("-interface-scale", 9)
	if err == nil || !strings.Contains(err.Error(), "-interface-scale") {
		t.Errorf("CheckInterfaceScale(9) = %v, want an error naming the flag", err)
	}
}

func TestNewCheckTextScaleRejectsAScaleOutsideItsBounds(t *testing.T) {
	t.Parallel()
	if err := container.NewCheckTextScale().Execute("-text-scale", 1); err != nil {
		t.Errorf("CheckTextScale(1) = %v, want nil", err)
	}
	err := container.NewCheckTextScale().Execute("-text-scale", 0.1)
	if err == nil || !strings.Contains(err.Error(), "-text-scale") {
		t.Errorf("CheckTextScale(0.1) = %v, want an error naming the flag", err)
	}
}
