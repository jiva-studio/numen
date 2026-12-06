// Package checkedint converts between integer widths without wrapping around.
// A Clamp function returns the nearest value the target holds. A ConvertTo...Bits
// function returns the value that has the same bits.
package checkedint

import (
	"math"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

// ClampInt32 returns n, or the nearest int32 when n does not fit.
func ClampInt32(n int) int32 {
	if n < math.MinInt32 {
		return math.MinInt32
	}
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n)
}

// ClampUint32 returns n, or the nearest uint32 when n does not fit.
func ClampUint32(n int) uint32 {
	if n < 0 {
		return 0
	}
	if n > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(n)
}

// ClampUint64 returns n, or 0 when n is negative.
func ClampUint64(n int) uint64 {
	if n < 0 {
		return 0
	}
	return uint64(n)
}

// ClampInt64ToUint64 returns n, or 0 when n is negative.
func ClampInt64ToUint64(n int64) uint64 {
	if n < 0 {
		return 0
	}
	return uint64(n)
}

// ClampUint64ToInt returns n, or the largest int when n does not fit.
func ClampUint64ToInt(n uint64) int {
	if n > math.MaxInt {
		return math.MaxInt
	}
	return int(n)
}

// ClampUint64ToInt64 returns n, or the largest int64 when n does not fit.
func ClampUint64ToInt64(n uint64) int64 {
	if n > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(n)
}

// ConvertToInt64Bits returns the signed value that has the same 64 bits as n.
func ConvertToInt64Bits(n uint64) int64 {
	if n <= math.MaxInt64 {
		return int64(n)
	}
	return -ClampUint64ToInt64(^n) - 1
}

// ConvertToUint64Bits returns the unsigned value that has the same 64 bits as n.
func ConvertToUint64Bits(n int64) uint64 {
	if n >= 0 {
		return uint64(n)
	}
	return ^ClampInt64ToUint64(-(n + 1))
}

// ClampUint16 returns n, or the nearest uint16 when n does not fit.
func ClampUint16(n int) uint16 {
	if n < 0 {
		return 0
	}
	if n > math.MaxUint16 {
		return math.MaxUint16
	}
	return uint16(n)
}

// ClampUint64ToUint32 returns n, or the largest uint32 when n does not fit.
func ClampUint64ToUint32(n uint64) uint32 {
	if n > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(n)
}

// ClampByte returns n, or the nearest byte when n does not fit.
func ClampByte(n int) byte {
	if n < 0 {
		return 0
	}
	if n > math.MaxUint8 {
		return math.MaxUint8
	}
	return byte(n)
}
