package number

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strconv"
)

// The size of a bound or a step.
const (
	maxBoundDigits   = 1024
	maxBoundExponent = 8192
	// The greatest Bits of an [IntegerSize]: 2^3401 has 1,024 digits, as many as a bound may have.
	MaxSizeBits = 3401
)

// The bounds and the step of a format, as given. A bound that is nil is not set.
type bounds struct {
	lower, upper *bound
	step         *Decimal
}

type bound struct {
	Decimal
	constraint Constraint
	exclusive  bool
}

// newBounds judges the five options that every format of a number takes, by their exact values.
func newBounds(min, exclusiveMin, max, exclusiveMax, multipleOf *Decimal) (bounds, error) {
	lower, err := oneBound(min, exclusiveMin, ConstraintMin, ConstraintExclusiveMin)
	if err != nil {
		return bounds{}, err
	}
	upper, err := oneBound(max, exclusiveMax, ConstraintMax, ConstraintExclusiveMax)
	if err != nil {
		return bounds{}, err
	}
	b := bounds{lower: lower, upper: upper}
	if multipleOf != nil {
		step := *multipleOf
		if err := checkSize(step, ConstraintMultipleOf); err != nil {
			return bounds{}, err
		}
		if step.Sign() <= 0 {
			return bounds{}, errors.New("number: MultipleOf is not above zero")
		}
		b.step = &step
	}
	return b, nil
}

// coherent refuses bounds that leave no value, or no multiple of the step, between them.
func (b bounds) coherent() error {
	lower, upper := b.lower, b.upper
	if lower == nil || upper == nil {
		return nil
	}
	switch order := lower.Cmp(upper.Decimal); {
	case order > 0:
		return fmt.Errorf("number: %s is above %s", lower.constraint, upper.constraint)
	case order == 0 && (lower.exclusive || upper.exclusive):
		return fmt.Errorf("number: no value is between %s and %s, which are equal",
			lower.constraint, upper.constraint)
	case b.step != nil && !multipleBetween(lower, upper, *b.step):
		return fmt.Errorf("number: no multiple of MultipleOf is between %s and %s",
			lower.constraint, upper.constraint)
	}
	return nil
}

func (b bounds) set() bool { return b.lower != nil || b.upper != nil || b.step != nil }

func oneBound(inclusive, exclusive *Decimal, name, exclusiveName Constraint) (*bound, error) {
	if inclusive != nil && exclusive != nil {
		return nil, fmt.Errorf("number: %s and %s are both set", name, exclusiveName)
	}
	value := inclusive
	if exclusive != nil {
		value, name = exclusive, exclusiveName
	}
	if value == nil {
		return nil, nil
	}
	return &bound{*value, name, exclusive != nil}, checkSize(*value, name)
}

func checkSize(d Decimal, name Constraint) error {
	if len(d.digits) > maxBoundDigits {
		return fmt.Errorf("number: %s has more than %d digits", name, maxBoundDigits)
	}
	if d.exponent < -maxBoundExponent || d.exponent > maxBoundExponent {
		return fmt.Errorf("number: the exponent of %s is not from -%d to %d",
			name, maxBoundExponent, maxBoundExponent)
	}
	return nil
}

// Whether some multiple of step is within two bounds, the lower no higher than the upper.
func multipleBetween(lower, upper *bound, step Decimal) bool {
	// In units of the least power of ten, all three are whole numbers.
	least := min(lower.exponent, upper.exponent, step.exponent)
	units := func(d Decimal) *big.Int {
		tens := new(big.Int).Exp(big.NewInt(10), big.NewInt(d.exponent-least), nil)
		return tens.Mul(tens, d.Unscaled())
	}
	low, high, size := units(lower.Decimal), units(upper.Decimal), units(step)
	// Div rounds down, the divisor being above zero.
	count := new(big.Int).Div(high, size)
	highest := count.Mul(count, size)
	if upper.exclusive && highest.Cmp(high) == 0 {
		highest.Sub(highest, size)
	}
	order := highest.Cmp(low)
	return order > 0 || order == 0 && !lower.exclusive
}

// Which bound or step a value breaks first, the lower, the upper, then the step, by order, which
// compares the value with a bound, and multiple, which answers whether it is a whole number of
// steps.
func (b bounds) judge(order func(Decimal) int, multiple func(Decimal) bool) fault {
	if l := b.lower; l != nil {
		if o := order(l.Decimal); o < 0 || o == 0 && l.exclusive {
			return constraintFault(l.constraint)
		}
	}
	if u := b.upper; u != nil {
		if o := order(u.Decimal); o > 0 || o == 0 && u.exclusive {
			return constraintFault(u.constraint)
		}
	}
	if b.step != nil && !multiple(*b.step) {
		return constraintFault(ConstraintMultipleOf)
	}
	return fault{}
}

// An IntegerSize is the size of an integer in bits, two's complement's range where it is signed,
// -2^(Bits-1) to 2^(Bits-1) - 1, and the raw bits' where it is not, 0 to 2^Bits - 1. Bits is from 1
// to [MaxSizeBits].
type IntegerSize struct {
	Bits   int64
	Signed bool
}

// The ends of a size, as integers, and their digits written out, the sign aside.
type sizeRange struct {
	IntegerSize
	least, greatest *big.Int
	digits          int64
}

func newSizeRange(s IntegerSize) (*sizeRange, error) {
	if s.Bits < 1 || s.Bits > MaxSizeBits {
		return nil, fmt.Errorf("number: the Bits of the size is %d, not from 1 to %d", s.Bits,
			MaxSizeBits)
	}
	r := &sizeRange{IntegerSize: s, least: new(big.Int)}
	if s.Signed {
		r.greatest = new(big.Int).Lsh(big.NewInt(1), uint(s.Bits-1))
		r.least.Neg(r.greatest)
		r.greatest.Sub(r.greatest, big.NewInt(1))
		r.digits = int64(len(r.least.String()) - 1)
	} else {
		r.greatest = new(big.Int).Lsh(big.NewInt(1), uint(s.Bits))
		r.greatest.Sub(r.greatest, big.NewInt(1))
		r.digits = int64(len(r.greatest.String()))
	}
	return r, nil
}

// takeSize judges a size where a format is made: its bits, a bound outside it, and bounds and a
// step that with it leave no value between them, each end of the size standing for a bound not
// given. A float's bounds are judged so as they round to its width, of bitSize bits, and every
// other format's as they are, where bitSize is 0. It answers nil where no size is given.
func takeSize(s *IntegerSize, b bounds, bitSize int) (*sizeRange, error) {
	if s == nil {
		return nil, nil
	}
	r, err := newSizeRange(*s)
	if err != nil {
		return nil, err
	}
	if err := r.coherent(b, bitSize == 0); err != nil {
		return nil, err
	}
	if bitSize == 0 {
		return r, nil
	}
	within := b
	end := func(x *big.Int) *bound {
		d := NewDecimalFromBigInt(x, 0)
		if f, _ := strconv.ParseFloat(d.String(), bitSize); math.IsInf(f, 0) {
			return nil // Every float of the width is within this end.
		}
		return &bound{d, "", false}
	}
	if within.lower == nil {
		within.lower = end(r.least)
	}
	if within.upper == nil {
		within.upper = end(r.greatest)
	}
	if _, err := newFloatBounds(within, bitSize); err != nil {
		return nil, errors.New("number: the size and the bounds leave no value between them")
	}
	return r, nil
}

// The size as an option answers it, and false where none is set.
func (r *sizeRange) answer() (IntegerSize, bool) {
	if r == nil {
		return IntegerSize{}, false
	}
	return r.IntegerSize, true
}

// Whether the size holds an integer. It makes nothing.
func (r *sizeRange) holds(x integer) bool {
	if x.sign() < 0 {
		return r.Signed && x.cmp(r.least) >= 0
	}
	return x.cmp(r.greatest) <= 0
}

// coherent refuses bounds outside the size's range, and bounds that with the size leave no value,
// or no multiple of the step, between them: a size's end stands for a bound not given.
func (r *sizeRange) coherent(b bounds, exact bool) error {
	least := &bound{NewDecimalFromBigInt(r.least, 0), "", false}
	greatest := &bound{NewDecimalFromBigInt(r.greatest, 0), "", false}
	for _, e := range []*bound{b.lower, b.upper} {
		if e != nil && (e.Cmp(least.Decimal) < 0 || e.Cmp(greatest.Decimal) > 0) {
			return fmt.Errorf("number: %s is outside the size", e.constraint)
		}
	}
	if !exact {
		return nil
	}
	within := bounds{lower: least, upper: greatest, step: b.step}
	if b.lower != nil {
		within.lower = b.lower
	}
	if b.upper != nil {
		within.upper = b.upper
	}
	if err := within.coherent(); err != nil {
		return errors.New("number: the size and the bounds leave no value between them")
	}
	return nil
}

// The bounds of an integer, as the least and the greatest integer each admits, and the step as the
// modulus that every multiple of it among the integers is a multiple of.
type integerBounds struct {
	bounds
	least, greatest *big.Int // nil where unset.
	modulus         *big.Int
	modulus64       uint64 // The modulus, where it has 64 bits or fewer, and 0 where it has more.
}

func newIntegerBounds(b bounds) integerBounds {
	ib := integerBounds{bounds: b}
	// floor(n / 10^k) and its ceiling, of a decimal d = n × 10^e.
	whole := func(d Decimal, up bool) *big.Int {
		n := d.Unscaled()
		if d.exponent >= 0 {
			return n.Mul(n, new(big.Int).Exp(big.NewInt(10), big.NewInt(d.exponent), nil))
		}
		tens := new(big.Int).Exp(big.NewInt(10), big.NewInt(-d.exponent), nil)
		q, m := new(big.Int).DivMod(n, tens, new(big.Int))
		if up && m.Sign() != 0 {
			q.Add(q, big.NewInt(1))
		}
		return q
	}
	if l := b.lower; l != nil {
		if l.exclusive {
			ib.least = whole(l.Decimal, false)
			ib.least.Add(ib.least, big.NewInt(1))
		} else {
			ib.least = whole(l.Decimal, true)
		}
	}
	if u := b.upper; u != nil {
		if u.exclusive {
			ib.greatest = whole(u.Decimal, true)
			ib.greatest.Sub(ib.greatest, big.NewInt(1))
		} else {
			ib.greatest = whole(u.Decimal, false)
		}
	}
	if s := b.step; s != nil {
		n := s.Unscaled()
		if s.exponent >= 0 {
			ib.modulus = n.Mul(n, new(big.Int).Exp(big.NewInt(10), big.NewInt(s.exponent), nil))
		} else {
			tens := new(big.Int).Exp(big.NewInt(10), big.NewInt(-s.exponent), nil)
			ib.modulus = n.Quo(n, new(big.Int).GCD(nil, nil, n, tens))
		}
		if ib.modulus.IsUint64() {
			ib.modulus64 = ib.modulus.Uint64()
		}
	}
	return ib
}

// Which bound or step an integer breaks first. It makes nothing where the integer and the modulus
// have 64 bits or fewer.
func (ib *integerBounds) judge(x integer) fault {
	if ib.least != nil && x.cmp(ib.least) < 0 {
		return constraintFault(ib.lower.constraint)
	}
	if ib.greatest != nil && x.cmp(ib.greatest) > 0 {
		return constraintFault(ib.upper.constraint)
	}
	if ib.modulus == nil {
		return fault{}
	}
	if x.big == nil && ib.modulus64 != 0 {
		if x.mag%ib.modulus64 == 0 {
			return fault{}
		}
		return constraintFault(ConstraintMultipleOf)
	}
	if x.big == nil {
		// The modulus has more than 64 bits, and only a zero is a multiple of it.
		if x.mag == 0 {
			return fault{}
		}
		return constraintFault(ConstraintMultipleOf)
	}
	if new(big.Int).Rem(x.big, ib.modulus).Sign() == 0 {
		return fault{}
	}
	return constraintFault(ConstraintMultipleOf)
}

// The bounds of a read of a float, each rounded once to the width, and the step, which judges the
// text's exact value.
type floatBounds struct {
	bounds
	least, greatest      float64 // The rounded bounds, ±Inf where unset.
	lowerOpen, upperOpen bool
}

func newFloatBounds(b bounds, bitSize int) (floatBounds, error) {
	fb := floatBounds{bounds: b, least: math.Inf(-1), greatest: math.Inf(1)}
	round := func(e *bound) (float64, error) {
		value, _ := strconv.ParseFloat(e.String(), bitSize)
		if math.IsInf(value, 0) {
			return 0, fmt.Errorf("number: %s rounds to an infinity of the width", e.constraint)
		}
		return value, nil
	}
	var err error
	if l := b.lower; l != nil {
		if fb.least, err = round(l); err != nil {
			return floatBounds{}, err
		}
		fb.lowerOpen = l.exclusive
	}
	if u := b.upper; u != nil {
		if fb.greatest, err = round(u); err != nil {
			return floatBounds{}, err
		}
		fb.upperOpen = u.exclusive
	}
	if b.lower == nil || b.upper == nil {
		return fb, nil
	}
	lowest, highest := fb.least, fb.greatest
	if fb.lowerOpen {
		lowest = next(lowest, math.Inf(1), bitSize)
	}
	if fb.upperOpen {
		highest = next(highest, math.Inf(-1), bitSize)
	}
	if lowest > highest {
		return floatBounds{}, fmt.Errorf("number: no float of the width is between %s and %s",
			b.lower.constraint, b.upper.constraint)
	}
	if b.step != nil && !multipleRounding(lowest, highest, *b.step, bitSize) {
		return floatBounds{}, fmt.Errorf("number: no multiple of MultipleOf has a float between %s and %s",
			b.lower.constraint, b.upper.constraint)
	}
	return fb, nil
}

// The float of a width beside x toward y.
func next(x, y float64, bitSize int) float64 {
	if bitSize == 32 {
		return float64(math.Nextafter32(float32(x), float32(y)))
	}
	return math.Nextafter(x, y)
}

// Whether some multiple of step is an exact value that rounds to a float from lowest to highest.
func multipleRounding(lowest, highest float64, step Decimal, bitSize int) bool {
	if math.IsInf(highest, 1) || math.IsInf(lowest, -1) {
		return true
	}
	// The values that round into the range run from halfway below the lowest float to halfway above
	// the highest, each end held where a value at it rounds into the range.
	greatest := uint(1024)
	if bitSize == 32 {
		greatest = 128
	}
	end := func(f, toward float64) (*big.Rat, bool) {
		a, b := new(big.Rat).SetFloat64(f), new(big.Rat)
		if beside := next(f, toward, bitSize); math.IsInf(beside, 0) {
			// Past the greatest float, halfway to the next power of two.
			b.SetInt(new(big.Int).Lsh(big.NewInt(1), greatest))
			if toward < 0 {
				b.Neg(b)
			}
		} else {
			b.SetFloat64(beside)
		}
		mid := a.Add(a, b)
		mid.Quo(mid, big.NewRat(2, 1))
		rounded, _ := strconv.ParseFloat(mid.FloatString(1100), bitSize)
		return mid, rounded == f
	}
	low, lowIn := end(lowest, math.Inf(-1))
	high, highIn := end(highest, math.Inf(1))
	s := new(big.Rat).SetFrac(step.Unscaled(), big.NewInt(1))
	tens := new(big.Int).Exp(big.NewInt(10), big.NewInt(abs(step.exponent)), nil)
	if step.exponent < 0 {
		s.Quo(s, new(big.Rat).SetInt(tens))
	} else {
		s.Mul(s, new(big.Rat).SetInt(tens))
	}
	// The least multiple at or above low, and above it where low is not held.
	q := new(big.Rat).Quo(low, s)
	k := new(big.Int).Quo(q.Num(), q.Denom())
	if q.Sign() < 0 && !q.IsInt() {
		k.Sub(k, big.NewInt(1))
	}
	m := new(big.Rat).Mul(new(big.Rat).SetInt(k), s)
	for m.Cmp(low) < 0 || m.Cmp(low) == 0 && !lowIn {
		m.Add(m, s)
	}
	order := m.Cmp(high)
	return order < 0 || order == 0 && highIn
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// Which bound or step a float breaks first: the bounds judge the float, and the step the exact
// value, which multiple answers of it.
func (fb *floatBounds) judge(value float64, multiple func(step Decimal) bool) fault {
	if l := fb.lower; l != nil && (value < fb.least || value == fb.least && fb.lowerOpen) {
		return constraintFault(l.constraint)
	}
	if u := fb.upper; u != nil && (value > fb.greatest || value == fb.greatest && fb.upperOpen) {
		return constraintFault(u.constraint)
	}
	if fb.step != nil && !multiple(*fb.step) {
		return constraintFault(ConstraintMultipleOf)
	}
	return fault{}
}
