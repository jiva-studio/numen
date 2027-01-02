package note

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestAMarkedNameIsReadBackAsTheNameAndTheRunsInIt(t *testing.T) {
	for _, c := range []struct {
		marked     string
		name       string
		targetPath []domain.UnitRange
	}{
		{"Entropy", "Entropy", nil},
		{"\x02\uffff\x03", "\uffff", []domain.UnitRange{{Start: 0, End: 1}}},
		{"\x02\U00010000\x03", "\U00010000", []domain.UnitRange{{Start: 0, End: 2}}},
		{"\x02Entropy\x03", "Entropy", []domain.UnitRange{{Start: 0, End: 7}}},
		{"The \x02Carnot\x03 cycle", "The Carnot cycle", []domain.UnitRange{{Start: 4, End: 10}}},
		{
			"\x02Heat\x03 and \x02work\x03",
			"Heat and work",
			[]domain.UnitRange{{Start: 0, End: 4}, {Start: 9, End: 13}},
		},
		// A run with no content produces no span.
		{"\x02\x03Entropy", "Entropy", nil},
		// A character outside the basic plane is two code units to a client,
		// and a run after one begins that much further along.
		{"👋 \x02Entropy\x03", "👋 Entropy", []domain.UnitRange{{Start: 3, End: 10}}},
		{"\x02👋\x03 Entropy", "👋 Entropy", []domain.UnitRange{{Start: 0, End: 2}}},
	} {
		name, pos := parseMarkedName(c.marked)
		if !strings.Contains(c.marked, opening) && pos != nil {
			t.Errorf("an unmarked name has ranges %v, want nil", pos)
		}
		if name != c.name {
			t.Errorf("split(%q) read %q, want %q", c.marked, name, c.name)
		}
		if len(pos) != len(c.targetPath) {
			t.Errorf("split(%q) marked %+v, want %+v", c.marked, pos, c.targetPath)
			continue
		}
		for i := range pos {
			if pos[i] != c.targetPath[i] {
				t.Errorf("split(%q) marked %+v, want %+v", c.marked, pos, c.targetPath)
				break
			}
		}
	}
}

func BenchmarkSplit(b *testing.B) {
	for _, c := range []struct{ name, marked string }{
		{"plain", "Entropy and the second law of thermodynamics"},
		{"one-run", "The \x02Carnot\x03 cycle and heat engines"},
		{"many-runs", "\x02Heat\x03 \x02and\x03 \x02work\x03 in \x02the\x03 \x02Carnot\x03 \x02cycle\x03 of \x02a\x03 \x02heat\x03 \x02engine\x03"},
		{"unicode", "👋 \x02Entropy\x03 😀 \x02энтропия\x03 \x02熵\x03 🔥\x02heat\x03"},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				parseMarkedName(c.marked)
			}
		})
	}
}

func splitReference(marked string) (string, []domain.UnitRange) {
	var name strings.Builder
	var offset []domain.UnitRange

	units, from := 0, -1
	for _, r := range marked {
		switch r {
		case '\x02':
			from = units
		case '\x03':
			if from >= 0 && units > from {
				offset = append(offset, domain.UnitRange{Start: from, End: units})
			}
			from = -1
		default:
			name.WriteRune(r)
			units++
			if r > 0xffff {
				units++
			}
		}
	}
	return name.String(), offset
}

func TestSplitReadsEveryMarkedNameAsTheReferenceDoes(t *testing.T) {
	alphabet := []rune{'a', 'Z', ' ', 'é', 'э', '熵', '👋', '😀', '\U0010FFFF', '\x02', '\x03', '\x02', '\x03'}
	rng := rand.New(rand.NewPCG(367, 1))
	for range 20000 {
		runes := make([]rune, rng.IntN(40))
		for j := range runes {
			runes[j] = alphabet[rng.IntN(len(alphabet))]
		}
		marked := string(runes)

		wantName, wantAt := splitReference(marked)
		gotName, gotAt := parseMarkedName(marked)
		if gotName != wantName {
			t.Fatalf("split(%q) read %q, want %q", marked, gotName, wantName)
		}
		if len(gotAt) != len(wantAt) {
			t.Fatalf("split(%q) marked %+v, want %+v", marked, gotAt, wantAt)
		}
		for k := range gotAt {
			if gotAt[k] != wantAt[k] {
				t.Fatalf("split(%q) marked %+v, want %+v", marked, gotAt, wantAt)
			}
		}
	}
}
