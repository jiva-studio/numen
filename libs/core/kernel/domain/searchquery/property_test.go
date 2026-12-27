package searchquery

import (
	"math"
	"testing"
)

func TestCompareWholeToFractionOrdersNumbersNoIntegerEquals(t *testing.T) {
	for _, c := range []struct {
		whole    int64
		fraction float64
		want     int
	}{
		{1, math.NaN(), 1},
		{1, maxInt64AsFloat, -1},
		{1, -maxInt64AsFloat * 2, 1},
		{5, 5.0, 0},
		{5, 4.9, 1},
	} {
		if got := compareWholeToFraction(c.whole, c.fraction); got != c.want {
			t.Errorf("compareWholeToFraction(%d, %v) = %d, want %d", c.whole, c.fraction, got, c.want)
		}
	}
}
