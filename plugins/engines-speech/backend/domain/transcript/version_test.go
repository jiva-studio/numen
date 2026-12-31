package transcript_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/transcript"
)

func TestHasWholeFindsAWholeTranscript(t *testing.T) {
	for _, test := range []struct {
		name     string
		versions []domain.TextVersion
		want     bool
	}{
		{"no versions", nil, false},
		{"partial transcript", []domain.TextVersion{{Kind: transcript.TextKind, IsPartial: true}}, false},
		{"whole other kind", []domain.TextVersion{{Kind: "summary"}}, false},
		{"whole transcript", []domain.TextVersion{{Kind: transcript.TextKind}}, true},
		{
			"whole transcript after partial",
			[]domain.TextVersion{
				{Kind: transcript.TextKind, IsPartial: true},
				{Kind: transcript.TextKind},
			},
			true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := transcript.HasWhole(test.versions); got != test.want {
				t.Errorf("HasWhole() = %t, want %t", got, test.want)
			}
		})
	}
}
