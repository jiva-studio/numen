// Package checkedint converts between integer widths without wrapping around:
// a value outside the target range becomes the nearest value inside it.
package checkedint

import "math"

// Int8 returns n, or the nearest int8 when n does not fit.
func Int8(n int) int8 {
	if n < math.MinInt8 {
		return math.MinInt8
	}
	if n > math.MaxInt8 {
		return math.MaxInt8
	}
	return int8(n)
}

// Byte returns n, or the nearest byte when n does not fit.
func Byte(n int) byte {
	if n < 0 {
		return 0
	}
	if n > math.MaxUint8 {
		return math.MaxUint8
	}
	return byte(n)
}

// Uint16 returns n, or the nearest uint16 when n does not fit.
func Uint16(n int) uint16 {
	if n < 0 {
		return 0
	}
	if n > math.MaxUint16 {
		return math.MaxUint16
	}
	return uint16(n)
}

// Int32 returns n, or the nearest int32 when n does not fit.
func Int32(n int) int32 {
	if n < math.MinInt32 {
		return math.MinInt32
	}
	if n > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(n)
}

// Uint32 returns n, or the nearest uint32 when n does not fit.
func Uint32(n int) uint32 {
	if n < 0 {
		return 0
	}
	if n > math.MaxUint32 {
		return math.MaxUint32
	}
	return uint32(n)
}

// Uint64 returns n, or 0 when n is negative.
func Uint64(n int) uint64 {
	if n < 0 {
		return 0
	}
	return uint64(n)
}

// Uint64FromInt64 returns n, or 0 when n is negative.
func Uint64FromInt64(n int64) uint64 {
	if n < 0 {
		return 0
	}
	return uint64(n)
}

// Int returns n, or the largest int when n does not fit.
func Int(n uint64) int {
	if n > math.MaxInt {
		return math.MaxInt
	}
	return int(n)
}

// Int64 returns n, or the largest int64 when n does not fit.
func Int64(n uint64) int64 {
	if n > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(n)
}

// Int8Bits returns the signed value that has the same eight bits as b.
func Int8Bits(b byte) int8 {
	if b < 1<<7 {
		return int8(b)
	}
	return Int8(int(b) - 1<<8)
}

// ByteBits returns the byte that has the same eight bits as x.
func ByteBits(x int8) byte {
	if x >= 0 {
		return byte(x)
	}
	return Byte(int(x) + 1<<8)
}

// Int64Bits returns the signed value that has the same 64 bits as n.
func Int64Bits(n uint64) int64 {
	if n <= math.MaxInt64 {
		return int64(n)
	}
	return -Int64(^n) - 1
}

// Uint64Bits returns the unsigned value that has the same 64 bits as n.
func Uint64Bits(n int64) uint64 {
	if n >= 0 {
		return uint64(n)
	}
	return ^Uint64FromInt64(-(n + 1))
}
