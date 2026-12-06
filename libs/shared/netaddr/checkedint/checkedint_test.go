package checkedint_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

func TestNarrowingKeepsFittingValuesAndClampsTheRest(t *testing.T) {
	t.Parallel()
	checks := []struct {
		name      string
		got, want any
	}{
		{"int8 low", checkedint.Int8(-1000), math.MinInt8},
		{"int8 fits", checkedint.Int8(-5), -5},
		{"int8 high", checkedint.Int8(1000), math.MaxInt8},
		{"byte low", checkedint.Byte(-1), 0},
		{"byte fits", checkedint.Byte(200), 200},
		{"byte high", checkedint.Byte(256), math.MaxUint8},
		{"uint16 low", checkedint.Uint16(-1), 0},
		{"uint16 fits", checkedint.Uint16(65535), math.MaxUint16},
		{"uint16 high", checkedint.Uint16(65536), math.MaxUint16},
		{"int32 low", checkedint.Int32(math.MinInt32 - 1), math.MinInt32},
		{"int32 fits", checkedint.Int32(-7), -7},
		{"int32 high", checkedint.Int32(math.MaxInt32 + 1), math.MaxInt32},
		{"uint32 low", checkedint.Uint32(-1), 0},
		{"uint32 fits", checkedint.Uint32(7), 7},
		{"uint32 high", checkedint.Uint32(math.MaxUint32 + 1), math.MaxUint32},
		{"uint64 negative", checkedint.Uint64(-3), 0},
		{"uint64 fits", checkedint.Uint64(3), 3},
		{"uint64 from int64 negative", checkedint.Uint64FromInt64(-3), 0},
		{"uint64 from int64 fits", checkedint.Uint64FromInt64(3), 3},
		{"int fits", checkedint.Int(3), 3},
		{"int64 fits", checkedint.Int64(3), 3},
		{"int64 high", checkedint.Int64(math.MaxUint64), math.MaxInt64},
	}
	for _, c := range checks {
		if fmt.Sprint(c.got) != fmt.Sprint(c.want) {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
	if got := checkedint.Int(math.MaxUint64); got != math.MaxInt {
		t.Errorf("int high = %d, want %d", got, math.MaxInt)
	}
}

func TestBitsKeepTheEightBitsOfTheValue(t *testing.T) {
	t.Parallel()
	value := int8(math.MinInt8)
	for {
		packed := checkedint.ByteBits(value)
		if int(packed) != (int(value)+256)%256 {
			t.Fatalf("ByteBits(%d) = %d", value, packed)
		}
		if back := checkedint.Int8Bits(packed); back != value {
			t.Fatalf("Int8Bits(ByteBits(%d)) = %d", value, back)
		}
		if value == math.MaxInt8 {
			return
		}
		value++
	}
}

func TestBits64KeepTheSixtyFourBitsOfTheValue(t *testing.T) {
	t.Parallel()
	for _, n := range []int64{0, 1, 42, math.MaxInt64, -1, -42, math.MinInt64} {
		packed := checkedint.Uint64Bits(n)
		if back := checkedint.Int64Bits(packed); back != n {
			t.Errorf("Int64Bits(Uint64Bits(%d)) = %d", n, back)
		}
	}
	if got := checkedint.Uint64Bits(-1); got != math.MaxUint64 {
		t.Errorf("Uint64Bits(-1) = %d, want %d", got, uint64(math.MaxUint64))
	}
	if got := checkedint.Int64Bits(1 << 63); got != math.MinInt64 {
		t.Errorf("Int64Bits(1<<63) = %d, want %d", got, int64(math.MinInt64))
	}
}
