package number

import (
	"errors"
	"fmt"
	"math"
	"math/big"
)

// The size of a bound or a step.
const (
	maxBoundDigits   = 1024
	maxBoundExponent = 8192
)

// ParserOptions says which values a [Parser] admits. A bound or a step that is nil is not set. Each
// judges the exact value that the text writes, and never the float it rounds to. So a Max past the
// greatest float admits a text that is read as an infinity.
//
// A bound or a step has at most 1,024 digits, and a power of ten from -8,192 to 8,192.
type ParserOptions struct {
	// AllowIntegralDecimals reads a decimal whose value is an integer, "1.0" or "1e3", where an
	// integer is asked for.
	AllowIntegralDecimals bool
	// RefuseOverflow refuses a finite number that a read of a float rounds to an infinity. It refuses
	// no ".inf", and nothing that is rounded to a zero.
	RefuseOverflow bool

	Min          *Decimal // The least value.
	ExclusiveMin *Decimal // What every value is above. It is not set with Min.
	Max          *Decimal // The greatest value.
	ExclusiveMax *Decimal // What every value is below. It is not set with Max.
	MultipleOf   *Decimal // What every value is a whole number of. It is above zero.
}

// A Parser reads the text of a number to its value. Its zero value reads by the zero [Grammar], and
// admits every value. A Parser never changes, and may be used by many goroutines at once.
//
// A text is refused as [Grammar.Parse] refuses it, then for a value its type does not hold, and
// then for a bound: the lower, the upper, then the step. Only the four reads of a float round.
type Parser struct {
	grammar               Grammar
	allowIntegralDecimals bool
	refuseOverflow        bool
	bounds                *bounds
}

type bounds struct {
	lower, upper *bound
	step         *Decimal
}

type bound struct {
	Decimal
	constraint Constraint
	exclusive  bool
}

// NewParser makes a parser of a grammar. It refuses options that no value can satisfy, a bound that
// is both inclusive and exclusive, a MultipleOf that is not above zero, and a bound or a step past
// its size.
func NewParser(grammar Grammar, options ParserOptions) (Parser, error) {
	p := Parser{
		grammar:               grammar,
		allowIntegralDecimals: options.AllowIntegralDecimals,
		refuseOverflow:        options.RefuseOverflow,
	}
	lower, err := oneBound(options.Min, options.ExclusiveMin, ConstraintMin, ConstraintExclusiveMin)
	if err != nil {
		return Parser{}, err
	}
	upper, err := oneBound(options.Max, options.ExclusiveMax, ConstraintMax, ConstraintExclusiveMax)
	if err != nil {
		return Parser{}, err
	}
	b := bounds{lower: lower, upper: upper}
	if options.MultipleOf != nil {
		step := *options.MultipleOf
		if err := checkSize(step, ConstraintMultipleOf); err != nil {
			return Parser{}, err
		}
		if step.Sign() <= 0 {
			return Parser{}, errors.New("number: MultipleOf is not above zero")
		}
		b.step = &step
	}
	if lower != nil && upper != nil {
		switch order := lower.Cmp(upper.Decimal); {
		case order > 0:
			return Parser{}, fmt.Errorf("number: %s is above %s", lower.constraint, upper.constraint)
		case order == 0 && (lower.exclusive || upper.exclusive):
			return Parser{}, fmt.Errorf("number: no value is between %s and %s, which are equal",
				lower.constraint, upper.constraint)
		case b.step != nil && !multipleBetween(lower, upper, *b.step):
			return Parser{}, fmt.Errorf("number: no multiple of MultipleOf is between %s and %s",
				lower.constraint, upper.constraint)
		}
	}
	if b != (bounds{}) {
		p.bounds = &b
	}
	return p, nil
}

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

// ParseInt64 reads an integer that an int64 holds.
func (p Parser) ParseInt64(text string) (int64, error) {
	f, err := p.grammar.Parse(text)
	if err != nil {
		return 0, err
	}
	value, err := f.int64(p.allowIntegralDecimals)
	if err != nil {
		return 0, err
	}
	if err := p.check(f); err != nil {
		return 0, err
	}
	return value, nil
}

// ParseBigInt reads an integer of any size that the grammar's MaxLength admits, in code points and
// in digits. The caller may change it.
func (p Parser) ParseBigInt(text string) (*big.Int, error) {
	f, err := p.grammar.Parse(text)
	if err != nil {
		return nil, err
	}
	value, err := f.bigInt(p.allowIntegralDecimals)
	if err != nil {
		return nil, err
	}
	if err := p.check(f); err != nil {
		return nil, err
	}
	return value, nil
}

// ParseFloat64 reads a number to the nearest float64, ties to even. One past the greatest is an
// infinity, unless RefuseOverflow is set, and one too small is a zero, each of the text's sign. It
// reads NaN and the infinities where the grammar admits them.
func (p Parser) ParseFloat64(text string) (float64, error) {
	return p.float(text, false, 64)
}

// ParseFloat32 reads a number to the nearest float32 as [Parser.ParseFloat64] reads one to the
// nearest float64, rounded once from the exact value.
func (p Parser) ParseFloat32(text string) (float32, error) {
	value, err := p.float(text, false, 32)
	return float32(value), err
}

// ParseHexFloat reads a hexadecimal floating constant of C, "0x1.8p3", to the nearest float64, as
// [Parser.ParseFloat64] reads a number. Only this and [Parser.ParseHexFloat32] take one, and
// neither needs AllowRadixPrefixes.
func (p Parser) ParseHexFloat(text string) (float64, error) {
	return p.float(text, true, 64)
}

// ParseHexFloat32 reads what [Parser.ParseHexFloat] does to the nearest float32, rounded once from
// the exact value.
func (p Parser) ParseHexFloat32(text string) (float32, error) {
	value, err := p.float(text, true, 32)
	return float32(value), err
}

func (p Parser) float(text string, hexFloat bool, bits int) (float64, error) {
	f, err := p.grammar.parse(text, hexFloat)
	if err != nil {
		return 0, err
	}
	value := f.round(bits)
	if p.refuseOverflow && math.IsInf(value, 0) && f.Kind() != KindInfinity {
		return 0, &ConstraintError{Constraint: ConstraintRefuseOverflow, Bound: -1}
	}
	if err := p.check(f); err != nil {
		return 0, err
	}
	return value, nil
}

// ParseDecimal reads a number to its exact value. The power of ten of a value's leading digit is
// from -6176 to 6144, IEEE 754 decimal128's with its subnormals, or the read is refused as
// [ConstraintExponent]: by default "1e200", "1e1024" and "1e-6176" are read, and "1e6145" and
// "1e-6177" refused. A zero is read whatever its exponent, which is held to -6176 to 0.
func (p Parser) ParseDecimal(text string) (Decimal, error) {
	f, err := p.grammar.Parse(text)
	if err != nil {
		return Decimal{}, err
	}
	value, err := f.Decimal()
	if err != nil {
		return Decimal{}, err
	}
	if err := p.check(f); err != nil {
		return Decimal{}, err
	}
	return value, nil
}

// Which bound the exact value of a form breaks first.
func (p Parser) check(f Form) error {
	if p.bounds == nil {
		return nil
	}
	var decimal Decimal
	var binary binary
	if f.Kind() == kindHexFloat {
		binary = f.binary()
	} else {
		decimal = f.exact()
	}
	// A NaN breaks every bound, an infinity the one on its side, and neither is a multiple.
	isNaN := f.Kind() == KindNaN
	order := func(b *bound) int {
		switch f.Kind() {
		case kindHexFloat:
			return binary.Cmp(b.Decimal)
		case KindInfinity:
			if f.Sign() == "-" {
				return -1
			}
			return 1
		}
		return decimal.Cmp(b.Decimal)
	}
	if b := p.bounds.lower; b != nil {
		if o := order(b); isNaN || o < 0 || o == 0 && b.exclusive {
			return &ConstraintError{Constraint: b.constraint, Bound: -1}
		}
	}
	if b := p.bounds.upper; b != nil {
		if o := order(b); isNaN || o > 0 || o == 0 && b.exclusive {
			return &ConstraintError{Constraint: b.constraint, Bound: -1}
		}
	}
	if step := p.bounds.step; step != nil {
		multiple := false
		switch f.Kind() {
		case KindNaN, KindInfinity:
		case kindHexFloat:
			multiple = binary.isMultipleOf(*step)
		default:
			multiple = decimal.isMultipleOf(*step)
		}
		if !multiple {
			return &ConstraintError{Constraint: ConstraintMultipleOf, Bound: -1}
		}
	}
	return nil
}
