package number

import (
	"math"
	"strconv"
)

// The digits and the exponent that a write spells a decimal with. A zero of a power of ten above 0
// is spelt as 0, and one below decimal128's as its least, since no read gives either back.
func decimalSpelling(d Decimal) (digits string, exponent int64, negative bool) {
	if d.digits == "" {
		return "0", min(max(d.exponent, leastExponent), 0), false
	}
	return d.digits, d.exponent, d.negative
}

// The length of a decimal's text, as appendDecimal spells it, which it counts without spelling it.
func decimalLength(d Decimal, plain bool) int64 {
	digits, e, negative := decimalSpelling(d)
	n := int64(len(digits))
	length := n
	if negative {
		length++
	}
	adjusted := n - 1 + e
	switch {
	case e == 0:
	case plain && e > 0:
		length += e
	case e < 0 && (plain || adjusted >= -6):
		if n+e > 0 {
			length++ // The point.
		} else {
			length += 2 - (n + e) // "0." and the zeros after it.
		}
	default:
		if n > 1 {
			length++
		}
		length += 2 + decimalDigits(abs(adjusted))
	}
	return length
}

// The digits of a number that is not negative, written in decimal. It makes nothing.
func decimalDigits(x int64) int64 {
	n := int64(1)
	for ; x >= 10; x /= 10 {
		n++
	}
	return n
}

// appendDecimal spells a decimal as the General Decimal Arithmetic's scientific string, with a
// lowercase 'e' and a sign on every exponent: plain where the exponent is 0 or below and the
// adjusted exponent is -6 or above, and otherwise the first digit, a point and the rest, and the
// adjusted exponent. With plain set it writes no exponent at all.
func appendDecimal(dst []byte, d Decimal, plain bool) []byte {
	digits, e, negative := decimalSpelling(d)
	if negative {
		dst = append(dst, '-')
	}
	n := int64(len(digits))
	adjusted := n - 1 + e
	switch {
	case e == 0:
		return append(dst, digits...)
	case plain && e > 0:
		dst = append(dst, digits...)
		for range e {
			dst = append(dst, '0')
		}
		return dst
	case e < 0 && (plain || adjusted >= -6):
		if point := n + e; point > 0 {
			dst = append(dst, digits[:point]...)
			dst = append(dst, '.')
			return append(dst, digits[point:]...)
		} else {
			dst = append(dst, '0', '.')
			for range -point {
				dst = append(dst, '0')
			}
			return append(dst, digits...)
		}
	}
	dst = append(dst, digits[0])
	if n > 1 {
		dst = append(dst, '.')
		dst = append(dst, digits[1:]...)
	}
	dst = append(dst, 'e')
	if adjusted < 0 {
		dst = append(dst, '-')
	} else {
		dst = append(dst, '+')
	}
	return strconv.AppendInt(dst, abs(adjusted), 10)
}

// appendFloat spells a float as ECMAScript's Number::toString does, of the fewest digits that read
// back to the same float of the width, with a negative zero kept as "-0", NaN as ".nan", and the
// infinities as ".inf" and "-.inf". With plain set it writes no exponent at all.
func appendFloat(dst []byte, v float64, bitSize int, plain bool) []byte {
	switch {
	case math.IsNaN(v):
		return append(dst, ".nan"...)
	case math.IsInf(v, 1):
		return append(dst, ".inf"...)
	case math.IsInf(v, -1):
		return append(dst, "-.inf"...)
	case v == 0 && math.Signbit(v):
		return append(dst, '-', '0')
	case v == 0:
		return append(dst, '0')
	}
	var scratch [32]byte
	e := strconv.AppendFloat(scratch[:0], math.Abs(v), 'e', -1, bitSize)
	// "d.ddde±XX": the digits, and n, the power of ten after the last of the point's place.
	var digits [24]byte
	k := 0
	i := 0
	for ; e[i] != 'e'; i++ {
		if e[i] != '.' {
			digits[k] = e[i]
			k++
		}
	}
	power := 0
	for _, c := range e[i+2:] {
		power = power*10 + int(c-'0')
	}
	if e[i+1] == '-' {
		power = -power
	}
	n := power + 1
	if v < 0 {
		dst = append(dst, '-')
	}
	switch {
	case k <= n && (plain || n <= 21):
		dst = append(dst, digits[:k]...)
		for range n - k {
			dst = append(dst, '0')
		}
		return dst
	case 0 < n && (plain || n <= 21):
		dst = append(dst, digits[:n]...)
		dst = append(dst, '.')
		return append(dst, digits[n:k]...)
	case n <= 0 && (plain || -6 < n):
		dst = append(dst, '0', '.')
		for range -n {
			dst = append(dst, '0')
		}
		return append(dst, digits[:k]...)
	}
	dst = append(dst, digits[0])
	if k > 1 {
		dst = append(dst, '.')
		dst = append(dst, digits[1:k]...)
	}
	dst = append(dst, 'e')
	if n-1 < 0 {
		dst = append(dst, '-')
	} else {
		dst = append(dst, '+')
	}
	return strconv.AppendInt(dst, int64(abs(int64(n-1))), 10)
}
