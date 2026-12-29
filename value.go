package number

import (
	"math"
	"math/big"
	"math/bits"
	"strconv"
	"strings"
)

// The value of a digit of any radix to 16, which the grammar has judged.
func digitValue(c byte) uint64 {
	switch {
	case c <= '9':
		return uint64(c - '0')
	case c >= 'a':
		return uint64(c-'a') + 10
	}
	return uint64(c-'A') + 10
}

// The digits of a span, its separators left out, as a string of their own.
func spanDigits[T text](text T, s span) string {
	var b strings.Builder
	b.Grow(s.to - s.from)
	for i := s.from; i < s.to; i++ {
		if text[i] != '_' {
			b.WriteByte(text[i])
		}
	}
	return b.String()
}

// The count of digits of a span, its separators left out.
func spanCount[T text](text T, s span) int64 {
	var n int64
	for i := s.from; i < s.to; i++ {
		if text[i] != '_' {
			n++
		}
	}
	return n
}

// The exponent of a float's parts as written. One too long for an int64 is taken for one that is
// past every limit.
func exponentOf[T text](text T, p parts) int64 {
	var value int64
	for i := p.exponent.from; i < p.exponent.to; i++ {
		if c := text[i]; c != '_' {
			value = min(value*10+int64(c-'0'), 1<<40)
		}
	}
	if p.exponentSign.to > p.exponentSign.from && text[p.exponentSign.from] == '-' {
		return -value
	}
	return value
}

// The significant digits of a decimal's parts: the digits of its integer part and its fraction
// together, from the first that is not zero, and the power of ten of the last.
type significand[T text] struct {
	text      T
	p         parts
	lead      int64 // The zeros before the first digit that is not zero.
	count     int64 // The digits from it, the trailing zeros among them; 0 of a zero.
	exponent  int64 // The power of ten of the last digit.
	negative  bool
	fractions int64
}

func significandOf[T text](text T, p parts) significand[T] {
	s := significand[T]{text: text, p: p}
	s.negative = p.sign.to > p.sign.from && text[p.sign.from] == '-'
	all := spanCount(text, p.digits) + spanCount(text, p.fraction)
	s.fractions = spanCount(text, p.fraction)
	s.each(func(c byte) bool {
		if c != '0' {
			return false
		}
		s.lead++
		return true
	})
	s.count = all - s.lead
	s.exponent = exponentOf(text, p) - s.fractions
	return s
}

// each hands every digit of the integer part and then the fraction, until f answers false.
func (s significand[T]) each(f func(c byte) bool) {
	for _, run := range [2]span{s.p.digits, s.p.fraction} {
		for i := run.from; i < run.to; i++ {
			if c := s.text[i]; c != '_' && !f(c) {
				return
			}
		}
	}
}

func (s significand[T]) zero() bool { return s.count == 0 }

// The power of ten of the leading digit, of a value that is not zero.
func (s significand[T]) adjusted() int64 { return s.count - 1 + s.exponent }

// The limit of decimal128's exponent that a value passes, as a fault.
func (s significand[T]) limit() fault {
	if s.zero() {
		return fault{}
	}
	switch a := s.adjusted(); {
	case a < leastExponent:
		return limitFault(LimitExponent, leastExponent, -1)
	case a > greatestExponent:
		return limitFault(LimitExponent, greatestExponent, -1)
	}
	return fault{}
}

// cmp is as [Decimal.Cmp] is, of the value of the parts and a decimal. It makes nothing.
func (s significand[T]) cmp(other Decimal) int {
	sign := 1
	switch {
	case s.zero():
		sign = 0
	case s.negative:
		sign = -1
	}
	if order := compare(sign, other.Sign()); order != 0 || sign == 0 {
		return order
	}
	top, otherTop := s.count+s.exponent, int64(len(other.digits))+other.exponent
	if order := compare(top, otherTop); order != 0 {
		return sign * order
	}
	digits := strings.TrimRight(other.digits, "0")
	order, i, skipped := 0, 0, int64(0)
	s.each(func(c byte) bool {
		if skipped < s.lead {
			skipped++
			return true
		}
		switch {
		case i < len(digits):
			order = compare(c, digits[i])
			i++
			return order == 0
		case c != '0':
			order = 1
			return false
		}
		return true
	})
	if order == 0 && i < len(digits) {
		order = -1
	}
	return sign * order
}

func compare[N int | int64 | byte](a, b N) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// The decimal of the parts, which shares nothing with the text.
// isMultipleOf is as [Decimal.isMultipleOf] is, of the value of the parts. It makes nothing where
// the two unscaled values have 19 digits or fewer.
func (s significand[T]) isMultipleOf(step Decimal) bool {
	if s.count <= 19 {
		var n uint64
		s.each(func(c byte) bool {
			n = n*10 + uint64(c-'0') // A zero before the first digit adds nothing.
			return true
		})
		if multiple, ok := multiple64(n, s.exponent, step); ok {
			return multiple
		}
	}
	return s.decimal().isMultipleOf(step)
}

func (s significand[T]) decimal() Decimal {
	if s.zero() {
		// A zero keeps the places after its point, and neither a sign, nor a power of ten above 0,
		// nor one below decimal128's.
		return Decimal{exponent: max(min(s.exponent, 0), leastExponent)}
	}
	var b strings.Builder
	b.Grow(int(s.count))
	skipped := int64(0)
	s.each(func(c byte) bool {
		if skipped < s.lead {
			skipped++
		} else {
			b.WriteByte(c)
		}
		return true
	})
	return Decimal{digits: b.String(), exponent: s.exponent, negative: s.negative}
}

// An integer that a read or a write judges: its sign and its magnitude in 64 bits, where they
// hold it, so that it makes nothing, and through math/big where they do not.
type integer struct {
	negative bool   // Never of a zero.
	mag      uint64 // Where big is nil.
	big      *big.Int
}

func (v *integer) setUint64(negative bool, m uint64) {
	*v = integer{negative: negative && m != 0, mag: m}
}

func (v *integer) setInt64(value int64) {
	if value < 0 {
		v.setUint64(true, uint64(-(value+1))+1)
		return
	}
	v.setUint64(false, uint64(value))
}

// setBig sets v to an integer of math/big, which it does not change.
func (v *integer) setBig(x *big.Int) {
	if x.BitLen() > 64 {
		*v = integer{negative: x.Sign() < 0, big: x}
		return
	}
	var m uint64
	for i, w := range x.Bits() {
		m |= uint64(w) << (uint(i) * bits.UintSize)
	}
	v.setUint64(x.Sign() < 0, m)
}

func (v integer) sign() int {
	switch {
	case v.big != nil:
		return v.big.Sign()
	case v.negative:
		return -1
	case v.mag == 0:
		return 0
	}
	return 1
}

// bigInt is the integer as a math/big one of its own.
func (v integer) bigInt() *big.Int {
	if v.big != nil {
		return new(big.Int).Set(v.big)
	}
	x := new(big.Int).SetUint64(v.mag)
	if v.negative {
		x.Neg(x)
	}
	return x
}

// The integer as a math/big one, which shares v's where it has one, and is new where not.
func (v integer) asBig() *big.Int {
	if v.big != nil {
		return v.big
	}
	return v.bigInt()
}

func (v integer) isInt64() bool {
	return v.big == nil && (v.negative && v.mag <= 1<<63 || !v.negative && v.mag < 1<<63)
}

func (v integer) int64() int64 {
	if v.negative {
		return -int64(v.mag-1) - 1
	}
	return int64(v.mag)
}

func (v integer) isUint64() bool { return v.big == nil && !v.negative }

// The decimal digits of the integer written out, the sign aside, "0" having one.
func (v integer) digits() int64 {
	if v.big != nil {
		return int64(len(new(big.Int).Abs(v.big).String()))
	}
	n := int64(1)
	for m := v.mag; m >= 10; m /= 10 {
		n++
	}
	return n
}

// cmp is -1, 0 or 1 as v is below, equal to or above x. It makes nothing where v has 64 bits.
func (v integer) cmp(x *big.Int) int {
	if v.big != nil {
		return v.big.Cmp(x)
	}
	if x.BitLen() > 64 {
		return -x.Sign()
	}
	var other integer
	other.setBig(x)
	switch {
	case v.negative != other.negative && v.negative:
		return -1
	case v.negative != other.negative:
		return 1
	}
	order := compare64(v.mag, other.mag)
	if v.negative {
		return -order
	}
	return order
}

// append writes the integer in decimal.
func (v integer) append(dst []byte) []byte {
	if v.big != nil {
		return v.big.Append(dst, 10)
	}
	if v.negative {
		dst = append(dst, '-')
	}
	return strconv.AppendUint(dst, v.mag, 10)
}

func compare64(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// setRun sets v to the value of a run of digits of a radix, its separators left out.
func setRun[T text](v *integer, text T, s span, radix uint64, negative bool) {
	var m uint64
	for i := s.from; i < s.to; i++ {
		if text[i] == '_' {
			continue
		}
		hi, lo := bits.Mul64(m, radix)
		lo, carry := bits.Add64(lo, digitValue(text[i]), 0)
		if hi != 0 || carry != 0 {
			x, _ := new(big.Int).SetString(spanDigits(text, s), int(radix))
			if negative {
				x.Neg(x)
			}
			v.setBig(x)
			return
		}
		m = lo
	}
	v.setUint64(negative, m)
}

// setSignificand sets v to the integer that a decimal's significant digits are, of an exponent
// that leaves no digit after the point.
func setSignificand[T text](v *integer, s significand[T], negative bool) {
	if s.zero() {
		v.setUint64(false, 0)
		return
	}
	digits := s.count + min(s.exponent, 0)
	var m uint64
	fits := true
	skipped, taken := int64(0), int64(0)
	s.each(func(c byte) bool {
		if skipped < s.lead {
			skipped++
			return true
		}
		hi, lo := bits.Mul64(m, 10)
		lo, carry := bits.Add64(lo, uint64(c-'0'), 0)
		m, fits = lo, fits && hi == 0 && carry == 0
		taken++
		return taken < digits && fits
	})
	for e := max(s.exponent, 0); fits && e > 0; e-- {
		hi, lo := bits.Mul64(m, 10)
		m, fits = lo, hi == 0
	}
	if fits {
		v.setUint64(negative, m)
		return
	}
	d := s.decimal()
	x, _ := new(big.Int).SetString(d.digits[:digits], 10)
	if s.exponent > 0 {
		x.Mul(x, new(big.Int).Exp(big.NewInt(10), big.NewInt(s.exponent), nil))
	}
	if negative {
		x.Neg(x)
	}
	v.setBig(x)
}

// The zeros that the significant digits end with.
func (s significand[T]) trailingZeros() int64 {
	var zeros int64
	skipped := int64(0)
	s.each(func(c byte) bool {
		if skipped < s.lead {
			skipped++
			return true
		}
		if c == '0' {
			zeros++
		} else {
			zeros = 0
		}
		return true
	})
	return zeros
}

// The nearest float of a width to the parts of a number or of a hexadecimal float, of a text of
// any kind. It rounds once, to an infinity where the value is past the greatest.
func nearest[T text](text T, from, to int, p parts, bitSize int) float64 {
	negative := p.sign.to > p.sign.from && text[p.sign.from] == '-'
	var value float64
	switch p.kind {
	case KindNaN:
		// The hub's NaN. That of math.NaN has another bit set.
		return math.Float64frombits(0x7ff8000000000000)
	case KindInfinity:
		value = math.Inf(1)
	case KindBasedInteger:
		radix := uint64(16)
		switch text[p.digits.from-1] {
		case 'o':
			radix = 8
		case 'b':
			radix = 2
		}
		var v integer
		setRun(&v, text, p.digits, radix, false)
		switch {
		case v.big == nil && bitSize == 32:
			value = float64(float32Of(v.mag))
		case v.big == nil:
			// A conversion of an integer rounds it to the nearest, ties to even, once.
			value = float64(v.mag)
		case bitSize == 32:
			single, _ := new(big.Float).SetInt(v.big).Float32()
			value = float64(single)
		default:
			value, _ = new(big.Float).SetInt(v.big).Float64()
		}
	default:
		value = math.Inf(1)
		if !overflows(text, to, p, bitSize) {
			value = parseFloat(text, p.sign.to, to, bitSize)
		}
	}
	if negative {
		return -value
	}
	return value
}

// The least magnitude of each width that rounds to an infinity: the greatest float and half its
// unit in the last place, 2^1024 - 2^970 and 2^128 - 2^103, at which a tie rounds to the even,
// the infinity.
var overflow64, overflow32 = halfPast(1024, 53), halfPast(128, 24)

func halfPast(emax, precision uint) Decimal {
	x := new(big.Int).Lsh(big.NewInt(1), emax)
	x.Sub(x, new(big.Int).Lsh(big.NewInt(1), emax-precision-1))
	return NewDecimalFromBigInt(x, 0)
}

// Whether the value of a float's text, its sign aside, rounds to an infinity of the width. It is
// asked before strconv is, since the error strconv answers of an overflow is made on the heap. It
// makes nothing.
func overflows[T text](text T, to int, p parts, bitSize int) bool {
	if at := p.sign.to; at+1 < to && text[at+1] == 'x' {
		return hexOverflows(text, p, bitSize)
	}
	s := significandOf(text, p)
	s.negative = false
	if bitSize == 32 {
		return s.cmp(overflow32) >= 0
	}
	return s.cmp(overflow64) >= 0
}

// Whether a hexadecimal float rounds to an infinity: its leading bit stands above the greatest
// power of two of the width, or at it and is followed by as many ones as reach half the unit
// in the last place past the greatest float.
func hexOverflows[T text](text T, p parts, bitSize int) bool {
	emax, precision := int64(1023), 53
	if bitSize == 32 {
		emax, precision = 127, 24
	}
	place := 4*spanCount(text, p.digits) + exponentOf(text, p)
	ones := 0
	for _, run := range [2]span{p.digits, p.fraction} {
		for i := run.from; i < run.to; i++ {
			c := text[i]
			if c == '_' {
				continue
			}
			for bit := 3; bit >= 0; bit-- {
				place--
				set := digitValue(c)>>bit&1 == 1
				switch {
				case ones == 0 && !set:
					continue
				case ones == 0 && place != emax:
					return place > emax
				case !set:
					return false
				}
				ones++
				if ones == precision+1 {
					return true
				}
			}
		}
	}
	return false
}

// The nearest float to a number's text, its sign aside, which the grammar has judged and which
// does not overflow, so that strconv answers no error. Its separators are left out. A text of no
// more than 32 octets is read from the stack, and a longer one from its own string: the text itself
// where it is a string with no separator, and a copy where not.
func parseFloat[T text](text T, from, to int, bitSize int) float64 {
	var buf [32]byte
	n := 0
	for i := from; i < to; i++ {
		if text[i] == '_' {
			continue
		}
		if n == len(buf) {
			return parseLongFloat(text, from, to, bitSize)
		}
		buf[n] = text[i]
		n++
	}
	value, _ := strconv.ParseFloat(string(buf[:n]), bitSize)
	return value
}

// The nearest float to a text of more than 32 octets: of a string of no separator, read where it
// is, and otherwise of a copy of its digits.
func parseLongFloat[T text](text T, from, to int, bitSize int) float64 {
	if s, ok := any(text).(string); ok && strings.IndexByte(s[from:to], '_') < 0 {
		value, _ := strconv.ParseFloat(s[from:to], bitSize)
		return value
	}
	value, _ := strconv.ParseFloat(spanDigits(text, span{from, to}), bitSize)
	return value
}

// The float32 nearest an integer, ties to even. A conversion of a uint64 to a float32 rounds
// twice on some platforms, through a float64, 386 among them: so one of more than 53 bits is first
// cut to 53, with a bit set where any cut bit was, which leaves the float64 exact and the float32's
// rounding as it was.
func float32Of(m uint64) float32 {
	n := bits.Len64(m)
	if n <= 53 {
		return float32(float64(m))
	}
	shift := n - 53
	cut := m >> shift
	if m&(1<<shift-1) != 0 {
		cut |= 1
	}
	return float32(math.Ldexp(float64(cut), shift))
}
