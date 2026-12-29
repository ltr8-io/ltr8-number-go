package number

import (
	"fmt"
	"math"
)

// A Reason is why a text is refused. The reasons are the same in every port of the library. A
// minor version may add one, so a switch over a Reason has a default.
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
	// ReasonNaN: the text is ".nan", which the grammar reads only with AllowSpecialValues, or which
	// a read of a float refuses under a bound or a step. The index is the number's first byte.
	ReasonNaN Reason = "NAN"
	// ReasonInfinity: the text is ".inf" or ".infinity", signed or not, which the grammar reads
	// only with AllowSpecialValues. The index is the number's first byte, its sign where it has
	// one.
	ReasonInfinity Reason = "INFINITY"
)

// A SyntaxError is the refusal of a text for what it says. It holds nothing of the text, so it is
// safe to log.
type SyntaxError struct {
	Reason Reason
	// Index counts bytes from the start of the text given, and not from the start of a range.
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
	case ReasonNaN:
		return fmt.Sprintf("number: NaN, which the format does not read, at index %d", e.Index)
	case ReasonInfinity:
		return fmt.Sprintf("number: an infinity, which the format does not read, at index %d", e.Index)
	}
	return fmt.Sprintf("number: %s at index %d", e.Reason, e.Index)
}

// A Constraint is an option that a text or its value breaks. Its text is the name of the option's
// field in the options of a format, or of a [DecimalWriter]. A minor version may add a constraint,
// so a switch over a Constraint has a default.
type Constraint string

const (
	ConstraintMinLength Constraint = "MinLength"
	ConstraintMaxLength Constraint = "MaxLength"
	// ConstraintRefuseOverflow: the nearest float to a finite number is an infinity, and the read
	// does not answer one: RefuseOverflow is set, or the format reads no infinity. A caller moves
	// it by setting AllowSpecialValues of a [FloatFormat], and leaving RefuseOverflow off.
	ConstraintRefuseOverflow Constraint = "RefuseOverflow"
	ConstraintMin            Constraint = "Min"
	ConstraintExclusiveMin   Constraint = "ExclusiveMin"
	ConstraintMax            Constraint = "Max"
	ConstraintExclusiveMax   Constraint = "ExclusiveMax"
	ConstraintMultipleOf     Constraint = "MultipleOf"
	// ConstraintSize: an integer is outside the [IntegerSize] of the format.
	ConstraintSize Constraint = "Size"
	// ConstraintMaxIntegerDigits: a [DecimalWriter]'s value has more digits before its point, once
	// rounded, than its MaxIntegerDigits.
	ConstraintMaxIntegerDigits Constraint = "MaxIntegerDigits"
)

// A ConstraintError is the refusal of a text or a value for an option that it breaks. It holds
// nothing of the text, so it is safe to log.
type ConstraintError struct {
	Constraint Constraint
	// Count is the length of the text a length refused, in code points, of the text read or of the
	// text a write would have written, and -1 for every other constraint. It is -1 too where
	// [ConstraintError.Digits] is set, since then the text is within the bound and its value,
	// written out, is not.
	Count int64
	// Bound is the length that ConstraintMinLength or ConstraintMaxLength allows, the bits of
	// ConstraintSize, the figure of ConstraintMaxIntegerDigits, and -1 for every other constraint.
	// It is the option's figure and nothing of the text. A caller that builds the error sets Count
	// and Bound, since Go's zero value is 0, and -1 means none.
	Bound int64
	// Digits is whether Bound counts the digits of an integer's value written out, and not the code
	// points of the text. "1e128" is five code points and 129 digits.
	Digits bool
	// Signed is the signedness of the size that ConstraintSize names, and false for every other.
	Signed bool
}

func (e *ConstraintError) Error() string {
	switch {
	case e.Constraint == ConstraintMinLength:
		return fmt.Sprintf("number: the text is %d code points, shorter than MinLength, %d",
			e.Count, e.Bound)
	case e.Constraint == ConstraintMaxLength && e.Digits:
		return fmt.Sprintf("number: the value is longer than MaxLength, %d digits written out",
			e.Bound)
	case e.Constraint == ConstraintMaxLength:
		return fmt.Sprintf("number: the text is %d code points, longer than MaxLength, %d",
			e.Count, e.Bound)
	case e.Constraint == ConstraintRefuseOverflow:
		return "number: the value rounds to an infinity, which the read does not answer"
	case e.Constraint == ConstraintSize && e.Signed:
		return fmt.Sprintf("number: the value is outside the signed size of %d bits", e.Bound)
	case e.Constraint == ConstraintSize:
		return fmt.Sprintf("number: the value is outside the unsigned size of %d bits", e.Bound)
	case e.Constraint == ConstraintMaxIntegerDigits:
		return fmt.Sprintf("number: the value has more than %d digits before its point", e.Bound)
	}
	return fmt.Sprintf("number: the value is refused by %s", e.Constraint)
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
	// LimitRange: an int64 or a uint64 was asked for and does not hold the value.
	LimitRange Limit = "RANGE"
	// LimitWidth: a float32 was asked of a [FloatFormat] of [WidthBinary64], and no float32 holds
	// the float64 that the text rounds to. Its bound is 32, and its index the number's first byte.
	LimitWidth Limit = "WIDTH"
)

// A LimitError is the refusal of a text whose value is past a [Limit]. It holds the limit, its
// figure and an index, and nothing of the text, so it is safe to log.
type LimitError struct {
	// Limit is the limit that the value is past.
	Limit Limit
	// Bound is the limit's figure on the side that the value passed: -6176 or 6144 of
	// [LimitExponent]; of [LimitRange], math.MinInt64 or math.MaxInt64 by the sign for an int64,
	// and 0 or -1, the raw bits of the greatest uint64, for a uint64; and 32 of [LimitWidth].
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
		return fmt.Sprintf("number: the value is out of the range of its type at index %d", e.Index)
	case LimitWidth:
		return fmt.Sprintf("number: no float32 holds the value at index %d", e.Index)
	}
	return fmt.Sprintf("number: %s at index %d", e.Limit, e.Index)
}

// A ParserError is a refusal of a read: a [*SyntaxError], a [*ConstraintError] or a [*LimitError],
// and no other type implements it. A caller finds any with errors.As and a pointer to a
// ParserError. A later version may add a kind of refusal, so a type switch over a ParserError has
// a default. It keeps its released name, though no parser is left: the formats read.
type ParserError interface {
	error
	parserError()
}

func (*SyntaxError) parserError()     {}
func (*ConstraintError) parserError() {}
func (*LimitError) parserError()      {}

// A TextReason is why a write cannot spell a value. A minor version may add one.
type TextReason string

const (
	// TextReasonWidth: a [FloatFormat] of [WidthBinary32] was given a float64 that no float32
	// holds.
	TextReasonWidth TextReason = "WIDTH"
	// TextReasonNil: a write was given a nil pointer, which is no value.
	TextReasonNil TextReason = "NIL"
	// TextReasonDenominator: a [RationalFormat] was given a denominator that is not above zero.
	TextReasonDenominator TextReason = "DENOMINATOR"
)

// A TextError is the refusal of a write of a value that the format cannot spell. It is no
// [ParserError], since no read gives it, and it holds nothing of the value.
type TextError struct {
	Reason TextReason
}

func (e *TextError) Error() string {
	switch e.Reason {
	case TextReasonWidth:
		return "number: no float32 holds the value, and the format is of binary32"
	case TextReasonNil:
		return "number: a nil is no value to write"
	case TextReasonDenominator:
		return "number: the denominator is not above zero"
	}
	return fmt.Sprintf("number: the value cannot be written, %s", e.Reason)
}

// rangeError is the refusal of a value that no int64 holds, with the bound on its side.
func rangeError(negative bool, index int) *LimitError {
	if negative {
		return &LimitError{Limit: LimitRange, Bound: math.MinInt64, Index: index}
	}
	return &LimitError{Limit: LimitRange, Bound: math.MaxInt64, Index: index}
}
