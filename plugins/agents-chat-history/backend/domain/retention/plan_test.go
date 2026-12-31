package retention

import "testing"

func TestPlansAreEqualOnlyWhenEveryPartMatches(t *testing.T) {
	create := func() Plan {
		return Plan{
			Current:  readTestPolicy(t, "months", 6),
			Proposed: readTestPolicy(t, "days", 90),
			Revision: 3,
			Expired:  []string{"first", "second"},
		}
	}
	if !create().IsEqual(create()) {
		t.Error("two plans with the same parts differ")
	}
	for name, change := range map[string]func(*Plan){
		"current policy":  func(p *Plan) { p.Current = readTestPolicy(t, "months", 7) },
		"proposed policy": func(p *Plan) { p.Proposed = readTestPolicy(t, "days", 91) },
		"revision":        func(p *Plan) { p.Revision = 4 },
		"expired chats":   func(p *Plan) { p.Expired = []string{"first"} },
	} {
		t.Run(name, func(t *testing.T) {
			changed := create()
			change(&changed)
			if create().IsEqual(changed) {
				t.Errorf("plans with a different %s are equal", name)
			}
		})
	}
}
