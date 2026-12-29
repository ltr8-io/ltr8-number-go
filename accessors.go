package number

// What each format answers of its options.

// AllowPlusSign answers the option of that name.
func (f *IntegerFormat) AllowPlusSign() bool {
	f.check()
	return f.r.plus
}

// AllowLeadingPoint answers the option of that name.
func (f *IntegerFormat) AllowLeadingPoint() bool {
	f.check()
	return f.r.point
}

// AllowSeparators answers the option of that name.
func (f *IntegerFormat) AllowSeparators() bool {
	f.check()
	return f.r.separators
}

// AllowRadixPrefixes answers the option of that name.
func (f *IntegerFormat) AllowRadixPrefixes() bool {
	f.check()
	return f.r.radix
}

// AllowSpecialValues answers the option of that name.
func (f *IntegerFormat) AllowSpecialValues() bool {
	f.check()
	return f.r.special
}

// AllowLeadingZeros answers the option of that name.
func (f *IntegerFormat) AllowLeadingZeros() bool {
	f.check()
	return f.r.zeros
}

// RefuseExponent answers the option of that name.
func (f *IntegerFormat) RefuseExponent() bool {
	f.check()
	return f.r.noExponent
}

// MinLength is the least length of a text, in code points: 0 where none is set.
func (f *IntegerFormat) MinLength() int64 {
	f.check()
	return f.r.minLength
}

// MaxLength is the greatest length of a text, in code points: [DefaultMaxLength] where none is set.
func (f *IntegerFormat) MaxLength() int64 {
	f.check()
	return f.r.maxLength
}

// MaxIntegerDigits answers the bound of that name, and false where it is not set.
func (f *IntegerFormat) MaxIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxInteger)
}

// MaxDecimalIntegerDigits answers the bound of that name, and false where it is not set.
func (f *IntegerFormat) MaxDecimalIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxDecimalInteger)
}

// MaxFractionDigits answers the bound of that name, and false where it is not set.
func (f *IntegerFormat) MaxFractionDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxFraction)
}

// Min answers the bound of that name, and false where it is not set.
func (f *IntegerFormat) Min() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.lower, false)
}

// ExclusiveMin answers the bound of that name, and false where it is not set.
func (f *IntegerFormat) ExclusiveMin() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.lower, true)
}

// Max answers the bound of that name, and false where it is not set.
func (f *IntegerFormat) Max() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.upper, false)
}

// ExclusiveMax answers the bound of that name, and false where it is not set.
func (f *IntegerFormat) ExclusiveMax() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.upper, true)
}

// MultipleOf answers the step, and false where it is not set.
func (f *IntegerFormat) MultipleOf() (Decimal, bool) {
	f.check()
	return f.multipleOf()
}

// AllowPlusSign answers the option of that name.
func (f *DecimalFormat) AllowPlusSign() bool {
	f.check()
	return f.r.plus
}

// AllowLeadingPoint answers the option of that name.
func (f *DecimalFormat) AllowLeadingPoint() bool {
	f.check()
	return f.r.point
}

// AllowSeparators answers the option of that name.
func (f *DecimalFormat) AllowSeparators() bool {
	f.check()
	return f.r.separators
}

// AllowRadixPrefixes answers the option of that name.
func (f *DecimalFormat) AllowRadixPrefixes() bool {
	f.check()
	return f.r.radix
}

// AllowSpecialValues answers the option of that name.
func (f *DecimalFormat) AllowSpecialValues() bool {
	f.check()
	return f.r.special
}

// AllowLeadingZeros answers the option of that name.
func (f *DecimalFormat) AllowLeadingZeros() bool {
	f.check()
	return f.r.zeros
}

// RefuseExponent answers the option of that name.
func (f *DecimalFormat) RefuseExponent() bool {
	f.check()
	return f.r.noExponent
}

// MinLength is the least length of a text, in code points: 0 where none is set.
func (f *DecimalFormat) MinLength() int64 {
	f.check()
	return f.r.minLength
}

// MaxLength is the greatest length of a text, in code points: [DefaultMaxLength] where none is set.
func (f *DecimalFormat) MaxLength() int64 {
	f.check()
	return f.r.maxLength
}

// MaxIntegerDigits answers the bound of that name, and false where it is not set.
func (f *DecimalFormat) MaxIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxInteger)
}

// MaxDecimalIntegerDigits answers the bound of that name, and false where it is not set.
func (f *DecimalFormat) MaxDecimalIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxDecimalInteger)
}

// MaxFractionDigits answers the bound of that name, and false where it is not set.
func (f *DecimalFormat) MaxFractionDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxFraction)
}

// Min answers the bound of that name, and false where it is not set.
func (f *DecimalFormat) Min() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.lower, false)
}

// ExclusiveMin answers the bound of that name, and false where it is not set.
func (f *DecimalFormat) ExclusiveMin() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.lower, true)
}

// Max answers the bound of that name, and false where it is not set.
func (f *DecimalFormat) Max() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.upper, false)
}

// ExclusiveMax answers the bound of that name, and false where it is not set.
func (f *DecimalFormat) ExclusiveMax() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.upper, true)
}

// MultipleOf answers the step, and false where it is not set.
func (f *DecimalFormat) MultipleOf() (Decimal, bool) {
	f.check()
	return f.multipleOf()
}

// AllowPlusSign answers the option of that name.
func (f *FloatFormat) AllowPlusSign() bool {
	f.check()
	return f.r.plus
}

// AllowLeadingPoint answers the option of that name.
func (f *FloatFormat) AllowLeadingPoint() bool {
	f.check()
	return f.r.point
}

// AllowSeparators answers the option of that name.
func (f *FloatFormat) AllowSeparators() bool {
	f.check()
	return f.r.separators
}

// AllowRadixPrefixes answers the option of that name.
func (f *FloatFormat) AllowRadixPrefixes() bool {
	f.check()
	return f.r.radix
}

// AllowSpecialValues answers the option of that name.
func (f *FloatFormat) AllowSpecialValues() bool {
	f.check()
	return f.r.special
}

// AllowLeadingZeros answers the option of that name.
func (f *FloatFormat) AllowLeadingZeros() bool {
	f.check()
	return f.r.zeros
}

// RefuseExponent answers the option of that name.
func (f *FloatFormat) RefuseExponent() bool {
	f.check()
	return f.r.noExponent
}

// MinLength is the least length of a text, in code points: 0 where none is set.
func (f *FloatFormat) MinLength() int64 {
	f.check()
	return f.r.minLength
}

// MaxLength is the greatest length of a text, in code points: [DefaultMaxLength] where none is set.
func (f *FloatFormat) MaxLength() int64 {
	f.check()
	return f.r.maxLength
}

// MaxIntegerDigits answers the bound of that name, and false where it is not set.
func (f *FloatFormat) MaxIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxInteger)
}

// MaxDecimalIntegerDigits answers the bound of that name, and false where it is not set.
func (f *FloatFormat) MaxDecimalIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxDecimalInteger)
}

// MaxFractionDigits answers the bound of that name, and false where it is not set.
func (f *FloatFormat) MaxFractionDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxFraction)
}

// Min answers the bound of that name, and false where it is not set.
func (f *FloatFormat) Min() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.lower, false)
}

// ExclusiveMin answers the bound of that name, and false where it is not set.
func (f *FloatFormat) ExclusiveMin() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.lower, true)
}

// Max answers the bound of that name, and false where it is not set.
func (f *FloatFormat) Max() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.upper, false)
}

// ExclusiveMax answers the bound of that name, and false where it is not set.
func (f *FloatFormat) ExclusiveMax() (Decimal, bool) {
	f.check()
	return optionalOf(f.b.upper, true)
}

// MultipleOf answers the step, and false where it is not set.
func (f *FloatFormat) MultipleOf() (Decimal, bool) {
	f.check()
	return f.multipleOf()
}

// AllowPlusSign answers the option of that name.
func (f *RationalFormat) AllowPlusSign() bool {
	f.check()
	return f.r.plus
}

// AllowLeadingPoint answers the option of that name.
func (f *RationalFormat) AllowLeadingPoint() bool {
	f.check()
	return f.r.point
}

// AllowSeparators answers the option of that name.
func (f *RationalFormat) AllowSeparators() bool {
	f.check()
	return f.r.separators
}

// AllowRadixPrefixes answers the option of that name.
func (f *RationalFormat) AllowRadixPrefixes() bool {
	f.check()
	return f.r.radix
}

// AllowSpecialValues answers the option of that name.
func (f *RationalFormat) AllowSpecialValues() bool {
	f.check()
	return f.r.special
}

// AllowLeadingZeros answers the option of that name.
func (f *RationalFormat) AllowLeadingZeros() bool {
	f.check()
	return f.r.zeros
}

// RefuseExponent answers the option of that name.
func (f *RationalFormat) RefuseExponent() bool {
	f.check()
	return f.r.noExponent
}

// MinLength is the least length of a text, in code points: 0 where none is set.
func (f *RationalFormat) MinLength() int64 {
	f.check()
	return f.r.minLength
}

// MaxLength is the greatest length of a text, in code points: [DefaultMaxLength] where none is set.
func (f *RationalFormat) MaxLength() int64 {
	f.check()
	return f.r.maxLength
}

// MaxIntegerDigits answers the bound of that name, and false where it is not set.
func (f *RationalFormat) MaxIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxInteger)
}

// MaxDecimalIntegerDigits answers the bound of that name, and false where it is not set.
func (f *RationalFormat) MaxDecimalIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxDecimalInteger)
}

// MaxFractionDigits answers the bound of that name, and false where it is not set.
func (f *RationalFormat) MaxFractionDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxFraction)
}

// AllowPlusSign answers the option of that name.
func (f *ComplexFormat) AllowPlusSign() bool {
	f.check()
	return f.r.plus
}

// AllowLeadingPoint answers the option of that name.
func (f *ComplexFormat) AllowLeadingPoint() bool {
	f.check()
	return f.r.point
}

// AllowSeparators answers the option of that name.
func (f *ComplexFormat) AllowSeparators() bool {
	f.check()
	return f.r.separators
}

// AllowRadixPrefixes answers the option of that name.
func (f *ComplexFormat) AllowRadixPrefixes() bool {
	f.check()
	return f.r.radix
}

// AllowSpecialValues answers the option of that name.
func (f *ComplexFormat) AllowSpecialValues() bool {
	f.check()
	return f.r.special
}

// AllowLeadingZeros answers the option of that name.
func (f *ComplexFormat) AllowLeadingZeros() bool {
	f.check()
	return f.r.zeros
}

// RefuseExponent answers the option of that name.
func (f *ComplexFormat) RefuseExponent() bool {
	f.check()
	return f.r.noExponent
}

// MinLength is the least length of a text, in code points: 0 where none is set.
func (f *ComplexFormat) MinLength() int64 {
	f.check()
	return f.r.minLength
}

// MaxLength is the greatest length of a text, in code points: [DefaultMaxLength] where none is set.
func (f *ComplexFormat) MaxLength() int64 {
	f.check()
	return f.r.maxLength
}

// MaxIntegerDigits answers the bound of that name, and false where it is not set.
func (f *ComplexFormat) MaxIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxInteger)
}

// MaxDecimalIntegerDigits answers the bound of that name, and false where it is not set.
func (f *ComplexFormat) MaxDecimalIntegerDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxDecimalInteger)
}

// MaxFractionDigits answers the bound of that name, and false where it is not set.
func (f *ComplexFormat) MaxFractionDigits() (int64, bool) {
	f.check()
	return digitBound(f.r.maxFraction)
}
