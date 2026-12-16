package number

import "fmt"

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
	// ReasonRange: an int64 was asked for and does not hold the value, or RefuseOverflow is set and
	// the nearest float to a finite number is an infinity.
	ReasonRange Reason = "RANGE"
)

// A ParseError is the refusal of a text for what it says. It holds nothing of the text, so it is
// safe to log.
type ParseError struct {
	Reason Reason
	// Index counts bytes from the start of the text given.
	Index int
}

func (e *ParseError) Error() string {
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
	case ReasonRange:
		return fmt.Sprintf("number: value out of range at index %d", e.Index)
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
	// ConstraintExponent is a rule of a decimal and no option: the value is not zero, and the
	// power of ten of its leading digit is outside IEEE 754 decimal128's, from -6176 to 6144,
	// subnormals included. It is judged after MaxLength and before Min.
	ConstraintExponent     Constraint = "Exponent"
	ConstraintMin          Constraint = "Min"
	ConstraintExclusiveMin Constraint = "ExclusiveMin"
	ConstraintMax          Constraint = "Max"
	ConstraintExclusiveMax Constraint = "ExclusiveMax"
	ConstraintMultipleOf   Constraint = "MultipleOf"
)

// A ConstraintError is the refusal of a text for an option that its length or its value breaks. It
// holds nothing of the text, so it is safe to log.
type ConstraintError struct {
	Constraint Constraint
	// Limit is the length that ConstraintMinLength or ConstraintMaxLength allows, and 0 for any
	// other constraint.
	Limit int
	// Digits is whether Limit counts the digits of an integer's value written out, and not the code
	// points of the text. "1e128" is five code points and 129 digits.
	Digits bool
}

func (e *ConstraintError) Error() string {
	switch {
	case e.Constraint == ConstraintMinLength:
		return fmt.Sprintf("number: text is shorter than MinLength, %d code points", e.Limit)
	case e.Constraint == ConstraintMaxLength && e.Digits:
		return fmt.Sprintf("number: value is longer than MaxLength, %d digits written out", e.Limit)
	case e.Constraint == ConstraintMaxLength:
		return fmt.Sprintf("number: text is longer than MaxLength, %d code points", e.Limit)
	case e.Constraint == ConstraintExponent:
		return fmt.Sprintf("number: the exponent of the value is outside the range of decimal128, "+
			"%d to %d", leastExponent, greatestExponent)
	}
	return fmt.Sprintf("number: value is refused by %s", e.Constraint)
}
