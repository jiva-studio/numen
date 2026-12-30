package restore_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
)

func TestProgress_IsNotCompleteWithAChangeLeftOut(t *testing.T) {
	for name, tc := range map[string]struct {
		leave func(p *restore.Progress)
		want  bool
	}{
		"nothing":              {leave: func(*restore.Progress) {}, want: true},
		"a held change":        {leave: func(p *restore.Progress) { p.Hold(3) }},
		"a conflict":           {leave: func(p *restore.Progress) { p.ReportConflict("Plan.md") }},
		"a file not saved":     {leave: func(p *restore.Progress) { p.AddUnsaved("Plan.md", 3) }},
		"an unverified change": {leave: func(p *restore.Progress) { p.AddUnverified() }},
		"another server state": {leave: func(p *restore.Progress) { p.SetVerdict(nil, restore.WentBack) }},
	} {
		t.Run(name, func(t *testing.T) {
			p := restore.NewProgress()
			p.Advance(5)
			tc.leave(p)
			if p.GetResult().IsComplete {
				t.Error("a pull that did not finish is complete")
			}
			p.FinishReading()
			if got := p.GetResult().IsComplete; got != tc.want {
				t.Errorf("IsComplete = %v, want %v", got, tc.want)
			}
		})
	}
}
