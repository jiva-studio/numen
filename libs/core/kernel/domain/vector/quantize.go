package vector

import "math"

// GetCoarseByteCount includes the last byte even when only some of its bits hold dimensions.
func GetCoarseByteCount(dimensions int) int {
	return (dimensions + 7) / 8
}

// QuantizeBits keeps one bit per dimension: the sign, which is the coarse pass's whole
// question. Dimension i is bit 7-i%8 of byte i/8, so the first dimension is the
// most significant bit of the first byte and a bit string reads left to right.
//
// A dimension that is exactly zero is stored as a zero bit.
func QuantizeBits(v []float32) []byte {
	out := make([]byte, GetCoarseByteCount(len(v)))
	for i, x := range v {
		if x > 0 {
			out[i/8] |= 1 << (7 - uint(i)%8)
		}
	}
	return out
}

// QuantizeCoarse is the one bit per dimension of a vector that has been quantized. It
// is read out of the bytes that are stored, so a vector bought and a vector
// reclaimed from the index carry the same bits.
//
// A dimension that quantized to zero is stored as a zero bit.
func QuantizeCoarse(q []int8) []byte {
	out := make([]byte, GetCoarseByteCount(len(q)))
	for i, x := range q {
		if x > 0 {
			out[i/8] |= 1 << (7 - uint(i)%8)
		}
	}
	return out
}

// QuantizeBytes keeps one byte per dimension, for the rerank, on the grid
// port.Int8Scale sets. Values beyond what that scale covers are clamped, and a
// clamped dimension is the one loss quantization here can do that rounding
// cannot undo.
func QuantizeBytes(v []float32) []int8 {
	out := make([]int8, len(v))
	for i, x := range v {
		q := math.Round(float64(x) / Int8Scale * 127)
		switch {
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT reason="with q >= 127 or q > 126, a rounded q equal to 127 is assigned 127"
		case q > 127:
			q = 127
		// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT reason="with q <= -127 or q < -126, a rounded q equal to -127 is assigned -127"
		case q < -127:
			q = -127
		}
		out[i] = int8(q)
	}
	return out
}

// ReadDimensions reads a stored vector back as the dimensions it holds, one per
// byte. It is what Bytes wrote, arriving from storage as unsigned.
func ReadDimensions(stored []byte) []int8 {
	if len(stored) == 0 {
		return nil
	}
	dimensions := make([]int8, len(stored))
	for i, one := range stored {
		dimensions[i] = readInt8(one)
	}
	return dimensions
}

// Normalize scales a vector to unit length, in place, and returns it. A vector
// of all zeros is returned unchanged: there is no direction to keep.
func Normalize(v []float32) []float32 {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	if sum == 0 {
		return v
	}
	norm := math.Sqrt(sum)
	for i, x := range v {
		v[i] = float32(float64(x) / norm)
	}
	return v
}

// ComputeSimilarityBytes is the cosine of the angle between a query vector and a raw
// byte vector from storage. Each product is converted to float32 before it is
// added, because the conversion keeps arm64 from fusing the multiply and the add
// into one rounding, so a ranking is the same on every architecture.
func ComputeSimilarityBytes(query []float32, stored []byte) float64 {
	if len(query) != len(stored) || len(query) == 0 {
		return 0
	}
	var dot0, dot1, dot2, dot3 float32
	var left0, left1, left2, left3 float32
	var right0, right1, right2, right3 int32

	n := len(stored)
	i := 0
	for ; i+3 < n; i += 4 {
		q0, s0 := query[i], getSignedValue(stored[i])
		q1, s1 := query[i+1], getSignedValue(stored[i+1])
		q2, s2 := query[i+2], getSignedValue(stored[i+2])
		q3, s3 := query[i+3], getSignedValue(stored[i+3])

		dot0 += float32(q0 * float32(s0))
		left0 += float32(q0 * q0)
		right0 += s0 * s0

		dot1 += float32(q1 * float32(s1))
		left1 += float32(q1 * q1)
		right1 += s1 * s1

		dot2 += float32(q2 * float32(s2))
		left2 += float32(q2 * q2)
		right2 += s2 * s2

		dot3 += float32(q3 * float32(s3))
		left3 += float32(q3 * q3)
		right3 += s3 * s3
	}

	dot := float64((dot0 + dot1) + (dot2 + dot3))
	remaining := float64((left0 + left1) + (left2 + left3))
	right := float64((right0 + right1) + (right2 + right3))

	for ; i < n; i++ {
		q, s := query[i], getSignedValue(stored[i])
		dot += float64(q * float32(s))
		remaining += float64(q * q)
		right += float64(s * s)
	}

	if remaining == 0 || right == 0 {
		return 0
	}
	return dot / math.Sqrt(remaining*right)
}

// Pack returns the stored bytes of a quantized vector.
func Pack(q []int8) []byte {
	out := make([]byte, len(q))
	for i, x := range q {
		out[i] = writeByte(x)
	}
	return out
}

func getSignedValue(b byte) int32 {
	return int32(b) - int32(b>>7)<<8
}

func readInt8(b byte) int8 {
	signed := int(getSignedValue(b))
	if signed < math.MinInt8 || signed > math.MaxInt8 {
		return 0
	}
	return int8(signed)
}

func writeByte(x int8) byte {
	unsigned := int(x) & 0xff
	if unsigned < 0 || unsigned > math.MaxUint8 {
		return 0
	}
	return byte(unsigned)
}
