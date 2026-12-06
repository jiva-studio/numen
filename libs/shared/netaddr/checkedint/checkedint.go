// Package checkedint converts between integer widths without wrapping around.
// A Clamp function returns the nearest value the target holds. A Reinterpret
// function returns the value that has the same bits.
package checkedint

import "math"

// ClampInt8 returns n, or the nearest int8 when n does not fit.
func ClampInt8(n int) int8 {
	if n < math.MinInt8 {
		return math.MinInt8
	}
	if n > math.MaxInt8 {
		return math.MaxInt8
	}
	return int8(n)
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

// ReinterpretByte returns the byte that has the same eight bits as x.
func ReinterpretByte(x int8) byte {
	if x >= 0 {
		return byte(x)
	}
	return ClampByte(int(x) + 1<<8)
}

// ReinterpretInt64 returns the signed value that has the same 64 bits as n.
func ReinterpretInt64(n uint64) int64 {
	if n <= math.MaxInt64 {
		return int64(n)
	}
	return -ClampUint64ToInt64(^n) - 1
}

// ReinterpretUint64 returns the unsigned value that has the same 64 bits as n.
func ReinterpretUint64(n int64) uint64 {
	if n >= 0 {
		return uint64(n)
	}
	return ^ClampInt64ToUint64(-(n + 1))
}
