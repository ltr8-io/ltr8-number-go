package number

import (
	"errors"
	"fmt"
	"math/big"
)

// The size of a bound or a step.
const (
	maxBoundDigits   = 1024
	maxBoundExponent = 8192
)

// ParserOptions says which values a [Parser] admits. A bound or a step that is nil is not set. Each
// judges the exact value that the text writes, and never the float64 it rounds to.
//
// A bound or a step has at most 1,024 digits, and a power of ten from -8,192 to 8,192.
type ParserOptions struct {
	// AllowIntegralDecimals reads a decimal whose value is an integer, "1.0" or "1e3", where an
	// integer is asked for.
	AllowIntegralDecimals bool

	Min          *Decimal // The least value.
	ExclusiveMin *Decimal // What every value is above. It is not set with Min.
	Max          *Decimal // The greatest value.
	ExclusiveMax *Decimal // What every value is below. It is not set with Max.
	MultipleOf   *Decimal // What every value is a whole number of. It is above zero.
}

// A Parser reads the text of a number to its value. Its zero value reads by the zero [Grammar], and
// admits every value. A Parser never changes, and may be used by many goroutines at once.
//
// A text is refused as [Grammar.Parse] refuses it, then for a value its type does not hold, and then
// for a bound: the lower, the upper, then the step. Nothing is lost silently: only
// [Parser.ParseFloat64] rounds.
type Parser struct {
	grammar               Grammar
	allowIntegralDecimals bool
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
	p := Parser{grammar: grammar, allowIntegralDecimals: options.AllowIntegralDecimals}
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

// ParseBigInt reads an integer of any size that the grammar's MaxLength admits, in bytes and in
// digits. The caller may change it.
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

// ParseFloat64 reads a number to the nearest float64, ties to even. A number past the greatest is
// refused, and one too small is a zero of its sign. It reads NaN and the infinities where the grammar
// admits them.
func (p Parser) ParseFloat64(text string) (float64, error) {
	f, err := p.grammar.Parse(text)
	if err != nil {
		return 0, err
	}
	value, err := f.Float64()
	if err != nil {
		return 0, err
	}
	if err := p.check(f); err != nil {
		return 0, err
	}
	return value, nil
}

// ParseDecimal reads a number to its exact value, of no more digits than the grammar's MaxLength
// when it is written out: by default "1e127" and "1e-127" are read, and "1e128" and "1e-128" refused.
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
	// A NaN breaks every bound, an infinity the one on its side, and neither is a multiple.
	isNaN, isInfinite := f.Kind() == KindNaN, f.Kind() == KindInfinity
	var value Decimal
	if !isNaN && !isInfinite {
		value = f.exact()
	}
	order := func(b *bound) int {
		switch {
		case !isInfinite:
			return value.Cmp(b.Decimal)
		case f.Sign() == "-":
			return -1
		}
		return 1
	}
	if b := p.bounds.lower; b != nil {
		if o := order(b); isNaN || o < 0 || o == 0 && b.exclusive {
			return &ConstraintError{Constraint: b.constraint}
		}
	}
	if b := p.bounds.upper; b != nil {
		if o := order(b); isNaN || o > 0 || o == 0 && b.exclusive {
			return &ConstraintError{Constraint: b.constraint}
		}
	}
	if step := p.bounds.step; step != nil && (isNaN || isInfinite || !value.isMultipleOf(*step)) {
		return &ConstraintError{Constraint: ConstraintMultipleOf}
	}
	return nil
}
