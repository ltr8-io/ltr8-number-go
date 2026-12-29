package number

// IntegerReadRefusal makes the error that a refused read of a [IntegerFormat] answers, in place of
// the library's own. Each method is handed the text that was read, as given, or a copy of the
// octets to the range's end of a Bytes read, the range, the format, and why, and answers the error,
// which must not be nil.
type IntegerReadRefusal interface {
	// Syntax is of a text that is not of the form, at an index.
	Syntax(text string, from, to int, f *IntegerFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit: count is its code points, and -1
	// where the bound is MaxLength of the digits of its value written out.
	Length(text string, from, to int, f *IntegerFormat, constraint Constraint, count, bound int64) error
	// Size is of an integer outside the size.
	Size(text string, from, to int, f *IntegerFormat, bits int64, signed bool) error
	// Constraint is of a value that a bound, the step refuses.
	Constraint(text string, from, to int, f *IntegerFormat, constraint Constraint) error
	// Limit is of a value past the range of the type it is read to.
	Limit(text string, from, to int, f *IntegerFormat, limit Limit, bound int64, index int) error
}

// IntegerWriteRefusal makes the error that a refused write of a [IntegerFormat] answers, in place
// of the library's own. A method handed text is handed the text the write would have written, or
// that given to AppendString, and never the value. Each answers the error, which must not be nil.
type IntegerWriteRefusal interface {
	// Syntax is of a text that the read refuses for its form: a run of digits past
	// MaxIntegerDigits, of a value, or any of a text as given.
	Syntax(text string, f *IntegerFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit, count its code points.
	Length(f *IntegerFormat, constraint Constraint, count, bound int64) error
	// Size is of an integer outside the size.
	Size(text string, f *IntegerFormat, bits int64, signed bool) error
	// Constraint is of a value that a bound or the step refuses.
	Constraint(text string, f *IntegerFormat, constraint Constraint) error
	// Unwritable is of a nil, as TextReasonNil.
	Unwritable(f *IntegerFormat, reason TextReason) error
}

// DecimalReadRefusal makes the error that a refused read of a [DecimalFormat] answers, in place of
// the library's own. Each method is handed the text that was read, as given, or a copy of the
// octets to the range's end of a Bytes read, the range, the format, and why, and answers the error,
// which must not be nil.
type DecimalReadRefusal interface {
	// Syntax is of a text that is not of the form, at an index.
	Syntax(text string, from, to int, f *DecimalFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit: count is its code points, and -1
	// where the bound is MaxLength of the digits of its value written out.
	Length(text string, from, to int, f *DecimalFormat, constraint Constraint, count, bound int64) error
	// Constraint is of a value that a bound, the step refuses.
	Constraint(text string, from, to int, f *DecimalFormat, constraint Constraint) error
	// Limit is of a value past the exponents of decimal128.
	Limit(text string, from, to int, f *DecimalFormat, limit Limit, bound int64, index int) error
}

// DecimalWriteRefusal makes the error that a refused write of a [DecimalFormat] answers, in place
// of the library's own. A method handed text is handed the text the write would have written, or
// that given to AppendString, and never the value. Each answers the error, which must not be nil.
type DecimalWriteRefusal interface {
	// Syntax is of a text that the read refuses for its form: a run of digits past its bound.
	Syntax(text string, f *DecimalFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit, count its code points.
	Length(f *DecimalFormat, constraint Constraint, count, bound int64) error
	// Constraint is of a value that a bound or the step refuses.
	Constraint(text string, f *DecimalFormat, constraint Constraint) error
	// Limit is of a value past the exponents of decimal128.
	Limit(text string, f *DecimalFormat, limit Limit, bound int64, index int) error
}

// FloatReadRefusal makes the error that a refused read of a [FloatFormat] answers, in place of the
// library's own. Each method is handed the text that was read, as given, or a copy of the octets
// to the range's end of a Bytes read, the range, the format, and why, and answers the error, which
// must not be nil.
type FloatReadRefusal interface {
	// Syntax is of a text that is not of the form, at an index.
	Syntax(text string, from, to int, f *FloatFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit: count is its code points, and -1
	// where the bound is MaxLength of the digits of its value written out.
	Length(text string, from, to int, f *FloatFormat, constraint Constraint, count, bound int64) error
	// Constraint is of a value that a bound, the step, or an overflow, refuses.
	Constraint(text string, from, to int, f *FloatFormat, constraint Constraint) error
	// Limit is of a float64 that no float32 holds, of ParseFloat32 or ParseHexFloat32 of a format
	// of binary64.
	Limit(text string, from, to int, f *FloatFormat, limit Limit, bound int64, index int) error
}

// FloatWriteRefusal makes the error that a refused write of a [FloatFormat] answers, in place of
// the library's own. A method handed text is handed the text the write would have written, or
// that given to AppendString, and never the value. Each answers the error, which must not be nil.
type FloatWriteRefusal interface {
	// Syntax is of a text that the read refuses for its form: a run of digits past its bound, or a
	// special value that the format does not read.
	Syntax(text string, f *FloatFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit, count its code points.
	Length(f *FloatFormat, constraint Constraint, count, bound int64) error
	// Constraint is of a value that a bound or the step, or an overflow, refuses.
	Constraint(text string, f *FloatFormat, constraint Constraint) error
	// Unwritable is of a float64 that no float32 holds, of a format of binary32, as
	// TextReasonWidth.
	Unwritable(f *FloatFormat, reason TextReason) error
}

// RationalReadRefusal makes the error that a refused read of a [RationalFormat] answers, in place
// of the library's own. Each method is handed the text that was read, as given, or a copy of the
// octets to the range's end of a Bytes read, the range, the format, and why, and answers the error,
// which must not be nil.
type RationalReadRefusal interface {
	// Syntax is of a text that is not of the form, at an index.
	Syntax(text string, from, to int, f *RationalFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit: count is its code points, and -1
	// where the bound is MaxLength of the digits of its value written out.
	Length(text string, from, to int, f *RationalFormat, constraint Constraint, count, bound int64) error
}

// RationalWriteRefusal makes the error that a refused write of a [RationalFormat] answers, in place
// of the library's own. A method handed text is handed the text the write would have written, or
// that given to AppendString, and never the value. Each answers the error, which must not be nil.
type RationalWriteRefusal interface {
	// Syntax is of a text that the read refuses for its form: of a text as given, or of terms whose
	// denominator is not above zero, handed the text they would have written.
	Syntax(text string, f *RationalFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit, count its code points.
	Length(f *RationalFormat, constraint Constraint, count, bound int64) error
	// Unwritable is of a nil, as TextReasonNil.
	Unwritable(f *RationalFormat, reason TextReason) error
}

// ComplexReadRefusal makes the error that a refused read of a [ComplexFormat] answers, in place of
// the library's own. Each method is handed the text that was read, as given, or a copy of the
// octets to the range's end of a Bytes read, the range, the format, and why, and answers the error,
// which must not be nil.
type ComplexReadRefusal interface {
	// Syntax is of a text that is not of the form, at an index.
	Syntax(text string, from, to int, f *ComplexFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit: count is its code points, and -1
	// where the bound is MaxLength of the digits of its value written out.
	Length(text string, from, to int, f *ComplexFormat, constraint Constraint, count, bound int64) error
	// Limit is of a part past the exponents of decimal128.
	Limit(text string, from, to int, f *ComplexFormat, limit Limit, bound int64, index int) error
}

// ComplexWriteRefusal makes the error that a refused write of a [ComplexFormat] answers, in place
// of the library's own. A method handed text is handed the text the write would have written, or
// that given to AppendString, and never the value. Each answers the error, which must not be nil.
type ComplexWriteRefusal interface {
	// Syntax is of a text that the read refuses for its form: of a text as given.
	Syntax(text string, f *ComplexFormat, reason Reason, index int) error
	// Length is of a text of a length the format does not admit, count its code points.
	Length(f *ComplexFormat, constraint Constraint, count, bound int64) error
	// Limit is of a value past the exponents of decimal128.
	Limit(text string, f *ComplexFormat, limit Limit, bound int64, index int) error
}
