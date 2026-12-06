package engine_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-templates/backend/domain/engine"
)

func TestResolveValues(t *testing.T) {
	fields := []engine.Field{
		{Kind: engine.KindText, Label: "Client", Options: nil, Default: "Acme"},
		{Kind: engine.KindText, Label: "Topic", Options: nil, Default: "none"},
		{Kind: engine.KindSelect, Label: "Mode", Options: []string{"fast", "slow"}, Default: "fast"},
	}
	got, err := engine.ResolveValues(fields, map[string]string{"Topic": "a\r\nb c\x07d", "Mode": "slow"})
	if err != nil {
		t.Fatal(err)
	}
	if got["Client"] != "Acme" || got["Topic"] != "a b cd" || got["Mode"] != "slow" {
		t.Errorf("values = %v, want the default of Client, the one-line Topic and Mode slow", got)
	}
}

func TestResolveValuesRefusesAnOptionThatIsNone(t *testing.T) {
	fields := []engine.Field{{Kind: engine.KindSelect, Label: "Mode", Options: []string{"fast", "slow"}, Default: "fast"}}
	if _, err := engine.ResolveValues(fields, map[string]string{"Mode": "medium"}); !errors.Is(err, engine.ErrNotAnOption) {
		t.Errorf("err = %v, want ErrNotAnOption", err)
	}
}

func TestResolveValuesKeepsAnEmptyGivenText(t *testing.T) {
	fields := []engine.Field{{Kind: engine.KindText, Label: "Client", Options: nil, Default: "Acme"}}
	got, err := engine.ResolveValues(fields, map[string]string{"Client": ""})
	if err != nil || got["Client"] != "" {
		t.Errorf("values = %v, err = %v, want the empty text kept", got, err)
	}
}
