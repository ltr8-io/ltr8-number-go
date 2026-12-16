package number

import (
	"fmt"
	"math"
)

// A Reason is why a text is refused. The reasons are the same in every port of the library, and a
// later version may add one.
type Reason string

const (
	// ReasonCharacter: no text of the form asked for continues with the character at the index.
	ReasonCharacter Reason = "CHARACTER"
	// ReasonEnd: the text ends before its form is complete, as "-", "1." and "" do.
	ReasonEnd Reason = "END"
	// ReasonDecimal: the text is a decimal, and an integer was asked for. The index is that of its
	// point, or of its exponent's letter where it has no point.
	ReasonDecimal Reason = "DECIMAL"
	// ReasonSpecialValue: the text is NaN or an infinity, and the type asked for holds neither.
	ReasonSpecialValue Reason = "SPECIAL_VALUE"
)

// A SyntaxError is the refusal of a text for what it says. It holds nothing of the text, so it is
// safe to log.
type SyntaxError struct {
	Reason Reason
	// Index counts bytes from the start of the text given.
	Index int
}

func (e *SyntaxError) Error() string {
	switch e.Reason {
	case ReasonCharacter:
		return fmt.Sprintf("number: unexpected character at index %d", e.Index)
	case ReasonEnd:
		return fmt.Sprintf("number: unexpected end of text at index %d", e.Index)
	case ReasonDecimal:
		return fmt.Sprintf("number: decimal where an integer is wanted, at index %d", e.Index)
	case ReasonSpecialValue:
		return fmt.Sprintf("number: NaN or infinity where a finite number is wanted, at index %d",
			e.Index)
	}
	return fmt.Sprintf("number: %s at index %d", e.Reason, e.Index)
}

// A Constraint is an option that a text or its value breaks. Its text is the name of the option's
// field in [GrammarOptions] or [ParserOptions]. A minor version may add a constraint, so a switch
// over a Constraint has a default.
type Constraint string

const (
	ConstraintMinLength Constraint = "MinLength"
	ConstraintMaxLength Constraint = "MaxLength"
	// ConstraintRefuseOverflow: RefuseOverflow is set, and the nearest float to a finite number is
	// an infinity. A caller moves it by turning RefuseOverflow off.
	ConstraintRefuseOverflow Constraint = "RefuseOverflow"
	ConstraintMin            Constraint = "Min"
	ConstraintExclusiveMin   Constraint = "ExclusiveMin"
	ConstraintMax            Constraint = "Max"
	ConstraintExclusiveMax   Constraint = "ExclusiveMax"
	ConstraintMultipleOf     Constraint = "MultipleOf"
)

// A ConstraintError is the refusal of a text for an option that its length or its value breaks. It
// holds nothing of the text, so it is safe to log.
type ConstraintError struct {
	Constraint Constraint
	// Bound is the length that ConstraintMinLength or ConstraintMaxLength allows, and -1 for any
	// other constraint. It is the option's figure and nothing of the text. A caller that builds the
	// error sets Bound, since Go's zero value is 0, and -1 means none.
	Bound int
	// Digits is whether Bound counts the digits of an integer's value written out, and not the code
	// points of the text. "1e128" is five code points and 129 digits.
	Digits bool
}

func (e *ConstraintError) Error() string {
	switch {
	case e.Constraint == ConstraintMinLength:
		return fmt.Sprintf("number: text is shorter than MinLength, %d code points", e.Bound)
	case e.Constraint == ConstraintMaxLength && e.Digits:
		return fmt.Sprintf("number: value is longer than MaxLength, %d digits written out", e.Bound)
	case e.Constraint == ConstraintMaxLength:
		return fmt.Sprintf("number: text is longer than MaxLength, %d code points", e.Bound)
	case e.Constraint == ConstraintRefuseOverflow:
		return "number: the value is past the greatest float, and RefuseOverflow is set"
	}
	return fmt.Sprintf("number: value is refused by %s", e.Constraint)
}

// A Limit is a bound that no option moves: a caller must store the value another way, or read it
// with another reader. Its text is the suite's. A minor version may add one, so a switch over a
// Limit has a default.
type Limit string

const (
	// LimitExponent: a decimal whose value is not zero, and whose leading digit's power of ten is
	// outside IEEE 754 decimal128's, from -6176 to 6144, subnormals included. It is judged after
	// MaxLength and before Min. Its index is -1.
	LimitExponent Limit = "EXPONENT"
	// LimitRange: an int64 was asked for and does not hold the value.
	LimitRange Limit = "RANGE"
)

// A LimitError is the refusal of a text whose value is past a [Limit]. It holds the limit, its
// figure and an index, and nothing of the text, so it is safe to log.
type LimitError struct {
	// Limit is the limit that the value is past.
	Limit Limit
	// Bound is the limit's figure on the side that the value passed: -6176 or 6144 of
	// [LimitExponent], and math.MinInt64 or math.MaxInt64 of [LimitRange], by the sign.
	Bound int64
	// Index counts bytes from the start of the text given, and is -1 where the limit names none,
	// as [LimitExponent] does.
	Index int
}

func (e *LimitError) Error() string {
	switch e.Limit {
	case LimitExponent:
		return fmt.Sprintf("number: the exponent of the value is outside the range of decimal128, "+
			"%d to %d", leastExponent, greatestExponent)
	case LimitRange:
		return fmt.Sprintf("number: value out of range of an int64 at index %d", e.Index)
	}
	return fmt.Sprintf("number: %s at index %d", e.Limit, e.Index)
}

// A ParserError is a refusal of a read: a [*SyntaxError], a [*ConstraintError] or a [*LimitError],
// and no other type implements it. A caller finds any with errors.As and a pointer to a
// ParserError. A later version may add a kind of refusal, so a type switch over a ParserError has
// a default.
type ParserError interface {
	error
	parserError()
}

func (*SyntaxError) parserError()     {}
func (*ConstraintError) parserError() {}
func (*LimitError) parserError()      {}

// rangeError is the refusal of a value that no int64 holds, with the bound on its side.
func rangeError(negative bool) *LimitError {
	if negative {
		return &LimitError{Limit: LimitRange, Bound: math.MinInt64}
	}
	return &LimitError{Limit: LimitRange, Bound: math.MaxInt64}
}
