package checkedint_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

func TestClampKeepsFittingValuesAndNarrowsTheRest(t *testing.T) {
	t.Parallel()
	checks := []struct {
		name      string
		got, want any
	}{
		{"byte low", checkedint.ClampByte(-1), byte(0)},
		{"byte fits", checkedint.ClampByte(200), byte(200)},
		{"byte high", checkedint.ClampByte(256), byte(math.MaxUint8)},
		{"int32 low", checkedint.ClampInt32(math.MinInt32 - 1), int32(math.MinInt32)},
		{"int32 fits", checkedint.ClampInt32(-7), int32(-7)},
		{"int32 high", checkedint.ClampInt32(math.MaxInt32 + 1), int32(math.MaxInt32)},
		{"uint16 low", checkedint.ClampUint16(-1), uint16(0)},
		{"uint16 fits", checkedint.ClampUint16(65535), uint16(math.MaxUint16)},
		{"uint16 high", checkedint.ClampUint16(65536), uint16(math.MaxUint16)},
		{"uint64 to uint32 fits", checkedint.ClampUint64ToUint32(7), uint32(7)},
		{"uint64 to uint32 just above max", checkedint.ClampUint64ToUint32(math.MaxUint32 + 1), uint32(math.MaxUint32)},
		{"uint64 to uint32 high", checkedint.ClampUint64ToUint32(math.MaxUint64), uint32(math.MaxUint32)},
		{"uint32 low", checkedint.ClampUint32(-1), uint32(0)},
		{"uint32 fits", checkedint.ClampUint32(7), uint32(7)},
		{"uint32 high", checkedint.ClampUint32(math.MaxUint32 + 1), uint32(math.MaxUint32)},
		{"uint64 negative boundary", checkedint.ClampUint64(-1), uint64(0)},
		{"uint64 negative", checkedint.ClampUint64(-3), uint64(0)},
		{"uint64 fits", checkedint.ClampUint64(3), uint64(3)},
		{"int64 to uint64 negative boundary", checkedint.ClampInt64ToUint64(-1), uint64(0)},
		{"int64 to uint64 negative", checkedint.ClampInt64ToUint64(-3), uint64(0)},
		{"int64 to uint64 fits", checkedint.ClampInt64ToUint64(3), uint64(3)},
		{"uint64 to int fits", checkedint.ClampUint64ToInt(3), 3},
		{"uint64 to int high", checkedint.ClampUint64ToInt(math.MaxUint64), math.MaxInt},
		{"uint64 to int64 fits", checkedint.ClampUint64ToInt64(3), int64(3)},
		{"uint64 to int64 high", checkedint.ClampUint64ToInt64(math.MaxUint64), int64(math.MaxInt64)},
	}
	for _, c := range checks {
		if fmt.Sprintf("%T %v", c.got, c.got) != fmt.Sprintf("%T %v", c.want, c.want) {
			t.Errorf("%s = %T %v, want %T %v", c.name, c.got, c.got, c.want, c.want)
		}
	}
}

func TestConvertToBitsKeepsTheBitsOfTheValue(t *testing.T) {
	t.Parallel()
	for _, n := range []int64{0, 1, 42, math.MaxInt64, -1, -42, math.MinInt64} {
		if back := checkedint.ConvertToInt64Bits(checkedint.ConvertToUint64Bits(n)); back != n {
			t.Errorf("ConvertToInt64Bits(ConvertToUint64Bits(%d)) = %d", n, back)
		}
	}
	if got := checkedint.ConvertToUint64Bits(-1); got != math.MaxUint64 {
		t.Errorf("ConvertToUint64Bits(-1) = %d, want %d", got, uint64(math.MaxUint64))
	}
	if got := checkedint.ConvertToInt64Bits(1 << 63); got != math.MinInt64 {
		t.Errorf("ConvertToInt64Bits(1<<63) = %d, want %d", got, int64(math.MinInt64))
	}
}
