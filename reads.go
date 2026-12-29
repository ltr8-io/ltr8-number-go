// The reads of each format, three forms of each verb.

package number

import "math/big"

// Parse reads an integer of any size, to a *big.Int that the caller may change.
func (f *IntegerFormat) Parse(text string) (*big.Int, error) {
	return parseWith(f, text, 0, len(text), readBigInt[string], refuseInteger[string])
}

// TryParse is [IntegerFormat.Parse] that answers false in place of an error. It makes none.
func (f *IntegerFormat) TryParse(text string) (*big.Int, bool) {
	return tryParseWith(f, text, 0, len(text), readBigInt[string])
}

// Valid reports whether [IntegerFormat.Parse] reads a text. It makes no error and builds no value.
func (f *IntegerFormat) Valid(text string) bool {
	return validWith(f, text, 0, len(text), readBigInt[string])
}

// ParseString answers the text as it is where [IntegerFormat.Parse] reads it, and refuses it as
// that read does.
func (f *IntegerFormat) ParseString(text string) (string, error) {
	return parseStringWith(f, text, 0, len(text), readBigInt[string], refuseInteger[string])
}

// TryParseString is [IntegerFormat.ParseString] that answers false in place of an error.
func (f *IntegerFormat) TryParseString(text string) (string, bool) {
	return tryParseStringWith(f, text, 0, len(text), readBigInt[string])
}

// ParseRange is [IntegerFormat.Parse] of the range [from, to) of a text, whose indexes count from
// the text's start. A range out of order or past len(text) panics.
func (f *IntegerFormat) ParseRange(text string, from, to int) (*big.Int, error) {
	return parseWith(f, text, from, to, readBigInt[string], refuseInteger[string])
}

// TryParseRange is [IntegerFormat.ParseRange] that answers false in place of an error. It makes
// none.
func (f *IntegerFormat) TryParseRange(text string, from, to int) (*big.Int, bool) {
	return tryParseWith(f, text, from, to, readBigInt[string])
}

// ValidRange reports whether [IntegerFormat.ParseRange] reads a text. It makes no error and builds
// no value.
func (f *IntegerFormat) ValidRange(text string, from, to int) bool {
	return validWith(f, text, from, to, readBigInt[string])
}

// ParseStringRange answers the text as it is where [IntegerFormat.ParseRange] reads it, and refuses
// it as that read does.
func (f *IntegerFormat) ParseStringRange(text string, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readBigInt[string], refuseInteger[string])
}

// TryParseStringRange is [IntegerFormat.ParseStringRange] that answers false in place of an error.
func (f *IntegerFormat) TryParseStringRange(text string, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readBigInt[string])
}

// ParseBytes is [IntegerFormat.Parse] of the range [from, to) of octets, whose indexes count from
// the start of text. A range out of order or past len(text) panics.
func (f *IntegerFormat) ParseBytes(text []byte, from, to int) (*big.Int, error) {
	return parseWith(f, text, from, to, readBigInt[[]byte], refuseInteger[[]byte])
}

// TryParseBytes is [IntegerFormat.ParseBytes] that answers false in place of an error. It makes
// none.
func (f *IntegerFormat) TryParseBytes(text []byte, from, to int) (*big.Int, bool) {
	return tryParseWith(f, text, from, to, readBigInt[[]byte])
}

// ValidBytes reports whether [IntegerFormat.ParseBytes] reads a text. It makes no error and builds
// no value.
func (f *IntegerFormat) ValidBytes(text []byte, from, to int) bool {
	return validWith(f, text, from, to, readBigInt[[]byte])
}

// ParseStringBytes answers the text as it is where [IntegerFormat.ParseBytes] reads it, and refuses
// it as that read does.
func (f *IntegerFormat) ParseStringBytes(text []byte, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readBigInt[[]byte], refuseInteger[[]byte])
}

// TryParseStringBytes is [IntegerFormat.ParseStringBytes] that answers false in place of an error.
func (f *IntegerFormat) TryParseStringBytes(text []byte, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readBigInt[[]byte])
}

// ParseInt64 reads an integer to an int64, and refuses one that no int64 holds as [LimitRange].
func (f *IntegerFormat) ParseInt64(text string) (int64, error) {
	return parseWith(f, text, 0, len(text), readInt64[string], refuseInteger[string])
}

// TryParseInt64 is [IntegerFormat.ParseInt64] that answers false in place of an error. It makes
// none.
func (f *IntegerFormat) TryParseInt64(text string) (int64, bool) {
	return tryParseWith(f, text, 0, len(text), readInt64[string])
}

// ParseInt64Range is [IntegerFormat.ParseInt64] of the range [from, to) of a text, whose indexes
// count from the text's start. A range out of order or past len(text) panics.
func (f *IntegerFormat) ParseInt64Range(text string, from, to int) (int64, error) {
	return parseWith(f, text, from, to, readInt64[string], refuseInteger[string])
}

// TryParseInt64Range is [IntegerFormat.ParseInt64Range] that answers false in place of an error. It
// makes none.
func (f *IntegerFormat) TryParseInt64Range(text string, from, to int) (int64, bool) {
	return tryParseWith(f, text, from, to, readInt64[string])
}

// ParseInt64Bytes is [IntegerFormat.ParseInt64] of the range [from, to) of octets, whose indexes
// count from the start of text. A range out of order or past len(text) panics.
func (f *IntegerFormat) ParseInt64Bytes(text []byte, from, to int) (int64, error) {
	return parseWith(f, text, from, to, readInt64[[]byte], refuseInteger[[]byte])
}

// TryParseInt64Bytes is [IntegerFormat.ParseInt64Bytes] that answers false in place of an error. It
// makes none.
func (f *IntegerFormat) TryParseInt64Bytes(text []byte, from, to int) (int64, bool) {
	return tryParseWith(f, text, from, to, readInt64[[]byte])
}

// ParseUint64 reads an integer to a uint64, and refuses one that no uint64 holds as [LimitRange].
func (f *IntegerFormat) ParseUint64(text string) (uint64, error) {
	return parseWith(f, text, 0, len(text), readUint64[string], refuseInteger[string])
}

// TryParseUint64 is [IntegerFormat.ParseUint64] that answers false in place of an error. It makes
// none.
func (f *IntegerFormat) TryParseUint64(text string) (uint64, bool) {
	return tryParseWith(f, text, 0, len(text), readUint64[string])
}

// ParseUint64Range is [IntegerFormat.ParseUint64] of the range [from, to) of a text, whose indexes
// count from the text's start. A range out of order or past len(text) panics.
func (f *IntegerFormat) ParseUint64Range(text string, from, to int) (uint64, error) {
	return parseWith(f, text, from, to, readUint64[string], refuseInteger[string])
}

// TryParseUint64Range is [IntegerFormat.ParseUint64Range] that answers false in place of an error.
// It makes none.
func (f *IntegerFormat) TryParseUint64Range(text string, from, to int) (uint64, bool) {
	return tryParseWith(f, text, from, to, readUint64[string])
}

// ParseUint64Bytes is [IntegerFormat.ParseUint64] of the range [from, to) of octets, whose indexes
// count from the start of text. A range out of order or past len(text) panics.
func (f *IntegerFormat) ParseUint64Bytes(text []byte, from, to int) (uint64, error) {
	return parseWith(f, text, from, to, readUint64[[]byte], refuseInteger[[]byte])
}

// TryParseUint64Bytes is [IntegerFormat.ParseUint64Bytes] that answers false in place of an error.
// It makes none.
func (f *IntegerFormat) TryParseUint64Bytes(text []byte, from, to int) (uint64, bool) {
	return tryParseWith(f, text, from, to, readUint64[[]byte])
}

// Parse reads a number to its exact value.
func (f *DecimalFormat) Parse(text string) (Decimal, error) {
	return parseWith(f, text, 0, len(text), readDecimal[string], refuseDecimal[string])
}

// TryParse is [DecimalFormat.Parse] that answers false in place of an error. It makes none.
func (f *DecimalFormat) TryParse(text string) (Decimal, bool) {
	return tryParseWith(f, text, 0, len(text), readDecimal[string])
}

// Valid reports whether [DecimalFormat.Parse] reads a text. It makes no error and builds no value.
func (f *DecimalFormat) Valid(text string) bool {
	return validWith(f, text, 0, len(text), readDecimal[string])
}

// ParseString answers the text as it is where [DecimalFormat.Parse] reads it, and refuses it as
// that read does.
func (f *DecimalFormat) ParseString(text string) (string, error) {
	return parseStringWith(f, text, 0, len(text), readDecimal[string], refuseDecimal[string])
}

// TryParseString is [DecimalFormat.ParseString] that answers false in place of an error.
func (f *DecimalFormat) TryParseString(text string) (string, bool) {
	return tryParseStringWith(f, text, 0, len(text), readDecimal[string])
}

// ParseRange is [DecimalFormat.Parse] of the range [from, to) of a text, whose indexes count from
// the text's start. A range out of order or past len(text) panics.
func (f *DecimalFormat) ParseRange(text string, from, to int) (Decimal, error) {
	return parseWith(f, text, from, to, readDecimal[string], refuseDecimal[string])
}

// TryParseRange is [DecimalFormat.ParseRange] that answers false in place of an error. It makes
// none.
func (f *DecimalFormat) TryParseRange(text string, from, to int) (Decimal, bool) {
	return tryParseWith(f, text, from, to, readDecimal[string])
}

// ValidRange reports whether [DecimalFormat.ParseRange] reads a text. It makes no error and builds
// no value.
func (f *DecimalFormat) ValidRange(text string, from, to int) bool {
	return validWith(f, text, from, to, readDecimal[string])
}

// ParseStringRange answers the text as it is where [DecimalFormat.ParseRange] reads it, and refuses
// it as that read does.
func (f *DecimalFormat) ParseStringRange(text string, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readDecimal[string], refuseDecimal[string])
}

// TryParseStringRange is [DecimalFormat.ParseStringRange] that answers false in place of an error.
func (f *DecimalFormat) TryParseStringRange(text string, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readDecimal[string])
}

// ParseBytes is [DecimalFormat.Parse] of the range [from, to) of octets, whose indexes count from
// the start of text. A range out of order or past len(text) panics.
func (f *DecimalFormat) ParseBytes(text []byte, from, to int) (Decimal, error) {
	return parseWith(f, text, from, to, readDecimal[[]byte], refuseDecimal[[]byte])
}

// TryParseBytes is [DecimalFormat.ParseBytes] that answers false in place of an error. It makes
// none.
func (f *DecimalFormat) TryParseBytes(text []byte, from, to int) (Decimal, bool) {
	return tryParseWith(f, text, from, to, readDecimal[[]byte])
}

// ValidBytes reports whether [DecimalFormat.ParseBytes] reads a text. It makes no error and builds
// no value.
func (f *DecimalFormat) ValidBytes(text []byte, from, to int) bool {
	return validWith(f, text, from, to, readDecimal[[]byte])
}

// ParseStringBytes answers the text as it is where [DecimalFormat.ParseBytes] reads it, and refuses
// it as that read does.
func (f *DecimalFormat) ParseStringBytes(text []byte, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readDecimal[[]byte], refuseDecimal[[]byte])
}

// TryParseStringBytes is [DecimalFormat.ParseStringBytes] that answers false in place of an error.
func (f *DecimalFormat) TryParseStringBytes(text []byte, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readDecimal[[]byte])
}

// Parse reads a number to the nearest float of the format's width, as a float64 that holds it.
func (f *FloatFormat) Parse(text string) (float64, error) {
	return parseWith(f, text, 0, len(text), readFloat64[string], refuseFloat[string])
}

// TryParse is [FloatFormat.Parse] that answers false in place of an error. It makes none.
func (f *FloatFormat) TryParse(text string) (float64, bool) {
	return tryParseWith(f, text, 0, len(text), readFloat64[string])
}

// Valid reports whether [FloatFormat.Parse] reads a text. It makes no error and builds no value.
func (f *FloatFormat) Valid(text string) bool {
	return validWith(f, text, 0, len(text), readFloat64[string])
}

// ParseString answers the text as it is where [FloatFormat.Parse] reads it, and refuses it as that
// read does.
func (f *FloatFormat) ParseString(text string) (string, error) {
	return parseStringWith(f, text, 0, len(text), readFloat64[string], refuseFloat[string])
}

// TryParseString is [FloatFormat.ParseString] that answers false in place of an error.
func (f *FloatFormat) TryParseString(text string) (string, bool) {
	return tryParseStringWith(f, text, 0, len(text), readFloat64[string])
}

// ParseRange is [FloatFormat.Parse] of the range [from, to) of a text, whose indexes count from the
// text's start. A range out of order or past len(text) panics.
func (f *FloatFormat) ParseRange(text string, from, to int) (float64, error) {
	return parseWith(f, text, from, to, readFloat64[string], refuseFloat[string])
}

// TryParseRange is [FloatFormat.ParseRange] that answers false in place of an error. It makes none.
func (f *FloatFormat) TryParseRange(text string, from, to int) (float64, bool) {
	return tryParseWith(f, text, from, to, readFloat64[string])
}

// ValidRange reports whether [FloatFormat.ParseRange] reads a text. It makes no error and builds no
// value.
func (f *FloatFormat) ValidRange(text string, from, to int) bool {
	return validWith(f, text, from, to, readFloat64[string])
}

// ParseStringRange answers the text as it is where [FloatFormat.ParseRange] reads it, and refuses
// it as that read does.
func (f *FloatFormat) ParseStringRange(text string, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readFloat64[string], refuseFloat[string])
}

// TryParseStringRange is [FloatFormat.ParseStringRange] that answers false in place of an error.
func (f *FloatFormat) TryParseStringRange(text string, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readFloat64[string])
}

// ParseBytes is [FloatFormat.Parse] of the range [from, to) of octets, whose indexes count from the
// start of text. A range out of order or past len(text) panics.
func (f *FloatFormat) ParseBytes(text []byte, from, to int) (float64, error) {
	return parseWith(f, text, from, to, readFloat64[[]byte], refuseFloat[[]byte])
}

// TryParseBytes is [FloatFormat.ParseBytes] that answers false in place of an error. It makes none.
func (f *FloatFormat) TryParseBytes(text []byte, from, to int) (float64, bool) {
	return tryParseWith(f, text, from, to, readFloat64[[]byte])
}

// ValidBytes reports whether [FloatFormat.ParseBytes] reads a text. It makes no error and builds no
// value.
func (f *FloatFormat) ValidBytes(text []byte, from, to int) bool {
	return validWith(f, text, from, to, readFloat64[[]byte])
}

// ParseStringBytes answers the text as it is where [FloatFormat.ParseBytes] reads it, and refuses
// it as that read does.
func (f *FloatFormat) ParseStringBytes(text []byte, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readFloat64[[]byte], refuseFloat[[]byte])
}

// TryParseStringBytes is [FloatFormat.ParseStringBytes] that answers false in place of an error.
func (f *FloatFormat) TryParseStringBytes(text []byte, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readFloat64[[]byte])
}

// ParseFloat32 reads a number as [FloatFormat.Parse] does, to a float32, and refuses one whose
// float no float32 holds as [LimitWidth].
func (f *FloatFormat) ParseFloat32(text string) (float32, error) {
	return parseWith(f, text, 0, len(text), readFloat32[string], refuseFloat[string])
}

// TryParseFloat32 is [FloatFormat.ParseFloat32] that answers false in place of an error. It makes
// none.
func (f *FloatFormat) TryParseFloat32(text string) (float32, bool) {
	return tryParseWith(f, text, 0, len(text), readFloat32[string])
}

// ParseFloat32Range is [FloatFormat.ParseFloat32] of the range [from, to) of a text, whose indexes
// count from the text's start. A range out of order or past len(text) panics.
func (f *FloatFormat) ParseFloat32Range(text string, from, to int) (float32, error) {
	return parseWith(f, text, from, to, readFloat32[string], refuseFloat[string])
}

// TryParseFloat32Range is [FloatFormat.ParseFloat32Range] that answers false in place of an error.
// It makes none.
func (f *FloatFormat) TryParseFloat32Range(text string, from, to int) (float32, bool) {
	return tryParseWith(f, text, from, to, readFloat32[string])
}

// ParseFloat32Bytes is [FloatFormat.ParseFloat32] of the range [from, to) of octets, whose indexes
// count from the start of text. A range out of order or past len(text) panics.
func (f *FloatFormat) ParseFloat32Bytes(text []byte, from, to int) (float32, error) {
	return parseWith(f, text, from, to, readFloat32[[]byte], refuseFloat[[]byte])
}

// TryParseFloat32Bytes is [FloatFormat.ParseFloat32Bytes] that answers false in place of an error.
// It makes none.
func (f *FloatFormat) TryParseFloat32Bytes(text []byte, from, to int) (float32, bool) {
	return tryParseWith(f, text, from, to, readFloat32[[]byte])
}

// ParseHexFloat reads C's hexadecimal floating constant, "0x1.8p3", its 'p' exponent required, to
// the nearest float of the format's width, as a float64 that holds it. The format's options are its
// own: its sign, separators and leading point, its lengths, bounds, step and ReadRefusal. Its 'p' is
// no exponent of a number, which RefuseExponent does not refuse, and a run of its digits is held to
// no bound on digits. It reads a hexadecimal float alone: "1.5" is refused [ReasonCharacter] at 0.
// It holds no special value, and refuses one whole [ReasonNaN] or [ReasonInfinity] at its start,
// and [ReasonSpecialValue] under AllowSpecialValues. It reads no infinity, and refuses a text that
// rounds to one [ConstraintRefuseOverflow] under every option.
//
// It is a function of the package, and not a method, so that a format has one read of each shape
// for a float64: a caller who binds by the signature finds [FloatFormat.Parse].
func ParseHexFloat(f *FloatFormat, text string) (float64, error) {
	return parseWith(f, text, 0, len(text), readHexFloat64[string], refuseFloat[string])
}

// TryParseHexFloat is [ParseHexFloat] that answers false in place of an error. It makes none.
func TryParseHexFloat(f *FloatFormat, text string) (float64, bool) {
	return tryParseWith(f, text, 0, len(text), readHexFloat64[string])
}

// ValidHexFloat reports whether [ParseHexFloat] reads a text. It makes no error and builds no
// value.
func ValidHexFloat(f *FloatFormat, text string) bool {
	return validWith(f, text, 0, len(text), readHexFloat64[string])
}

// ParseHexFloatRange is [ParseHexFloat] of the range [from, to) of a text, whose indexes count from
// the text's start. A range out of order or past len(text) panics.
func ParseHexFloatRange(f *FloatFormat, text string, from, to int) (float64, error) {
	return parseWith(f, text, from, to, readHexFloat64[string], refuseFloat[string])
}

// TryParseHexFloatRange is [ParseHexFloatRange] that answers false in place of an error. It makes
// none.
func TryParseHexFloatRange(f *FloatFormat, text string, from, to int) (float64, bool) {
	return tryParseWith(f, text, from, to, readHexFloat64[string])
}

// ValidHexFloatRange reports whether [ParseHexFloatRange] reads a text. It makes no error and
// builds no value.
func ValidHexFloatRange(f *FloatFormat, text string, from, to int) bool {
	return validWith(f, text, from, to, readHexFloat64[string])
}

// ParseHexFloatBytes is [ParseHexFloat] of the range [from, to) of octets, whose indexes count from
// the start of text. A range out of order or past len(text) panics.
func ParseHexFloatBytes(f *FloatFormat, text []byte, from, to int) (float64, error) {
	return parseWith(f, text, from, to, readHexFloat64[[]byte], refuseFloat[[]byte])
}

// TryParseHexFloatBytes is [ParseHexFloatBytes] that answers false in place of an error. It makes
// none.
func TryParseHexFloatBytes(f *FloatFormat, text []byte, from, to int) (float64, bool) {
	return tryParseWith(f, text, from, to, readHexFloat64[[]byte])
}

// ValidHexFloatBytes reports whether [ParseHexFloatBytes] reads a text. It makes no error and
// builds no value.
func ValidHexFloatBytes(f *FloatFormat, text []byte, from, to int) bool {
	return validWith(f, text, from, to, readHexFloat64[[]byte])
}

// ParseHexFloat32 reads a hexadecimal float as [ParseHexFloat] does, to a float32, and refuses one
// whose float no float32 holds as [LimitWidth].
func ParseHexFloat32(f *FloatFormat, text string) (float32, error) {
	return parseWith(f, text, 0, len(text), readHexFloat32[string], refuseFloat[string])
}

// TryParseHexFloat32 is [ParseHexFloat32] that answers false in place of an error. It makes none.
func TryParseHexFloat32(f *FloatFormat, text string) (float32, bool) {
	return tryParseWith(f, text, 0, len(text), readHexFloat32[string])
}

// ParseHexFloat32Range is [ParseHexFloat32] of the range [from, to) of a text, whose indexes count
// from the text's start. A range out of order or past len(text) panics.
func ParseHexFloat32Range(f *FloatFormat, text string, from, to int) (float32, error) {
	return parseWith(f, text, from, to, readHexFloat32[string], refuseFloat[string])
}

// TryParseHexFloat32Range is [ParseHexFloat32Range] that answers false in place of an error. It
// makes none.
func TryParseHexFloat32Range(f *FloatFormat, text string, from, to int) (float32, bool) {
	return tryParseWith(f, text, from, to, readHexFloat32[string])
}

// ParseHexFloat32Bytes is [ParseHexFloat32] of the range [from, to) of octets, whose indexes count
// from the start of text. A range out of order or past len(text) panics.
func ParseHexFloat32Bytes(f *FloatFormat, text []byte, from, to int) (float32, error) {
	return parseWith(f, text, from, to, readHexFloat32[[]byte], refuseFloat[[]byte])
}

// TryParseHexFloat32Bytes is [ParseHexFloat32Bytes] that answers false in place of an error. It
// makes none.
func TryParseHexFloat32Bytes(f *FloatFormat, text []byte, from, to int) (float32, bool) {
	return tryParseWith(f, text, from, to, readHexFloat32[[]byte])
}

// Parse reads a fraction to a *big.Rat, in its lowest terms, which the caller may change.
func (f *RationalFormat) Parse(text string) (*big.Rat, error) {
	return parseWith(f, text, 0, len(text), readRat[string], refuseRational[string])
}

// TryParse is [RationalFormat.Parse] that answers false in place of an error. It makes none.
func (f *RationalFormat) TryParse(text string) (*big.Rat, bool) {
	return tryParseWith(f, text, 0, len(text), readRat[string])
}

// Valid reports whether [RationalFormat.Parse] reads a text. It makes no error and builds no value.
func (f *RationalFormat) Valid(text string) bool {
	return validWith(f, text, 0, len(text), readRat[string])
}

// ParseString answers the text as it is where [RationalFormat.Parse] reads it, and refuses it as
// that read does.
func (f *RationalFormat) ParseString(text string) (string, error) {
	return parseStringWith(f, text, 0, len(text), readRat[string], refuseRational[string])
}

// TryParseString is [RationalFormat.ParseString] that answers false in place of an error.
func (f *RationalFormat) TryParseString(text string) (string, bool) {
	return tryParseStringWith(f, text, 0, len(text), readRat[string])
}

// ParseRange is [RationalFormat.Parse] of the range [from, to) of a text, whose indexes count from
// the text's start. A range out of order or past len(text) panics.
func (f *RationalFormat) ParseRange(text string, from, to int) (*big.Rat, error) {
	return parseWith(f, text, from, to, readRat[string], refuseRational[string])
}

// TryParseRange is [RationalFormat.ParseRange] that answers false in place of an error. It makes
// none.
func (f *RationalFormat) TryParseRange(text string, from, to int) (*big.Rat, bool) {
	return tryParseWith(f, text, from, to, readRat[string])
}

// ValidRange reports whether [RationalFormat.ParseRange] reads a text. It makes no error and builds
// no value.
func (f *RationalFormat) ValidRange(text string, from, to int) bool {
	return validWith(f, text, from, to, readRat[string])
}

// ParseStringRange answers the text as it is where [RationalFormat.ParseRange] reads it, and
// refuses it as that read does.
func (f *RationalFormat) ParseStringRange(text string, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readRat[string], refuseRational[string])
}

// TryParseStringRange is [RationalFormat.ParseStringRange] that answers false in place of an error.
func (f *RationalFormat) TryParseStringRange(text string, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readRat[string])
}

// ParseBytes is [RationalFormat.Parse] of the range [from, to) of octets, whose indexes count from
// the start of text. A range out of order or past len(text) panics.
func (f *RationalFormat) ParseBytes(text []byte, from, to int) (*big.Rat, error) {
	return parseWith(f, text, from, to, readRat[[]byte], refuseRational[[]byte])
}

// TryParseBytes is [RationalFormat.ParseBytes] that answers false in place of an error. It makes
// none.
func (f *RationalFormat) TryParseBytes(text []byte, from, to int) (*big.Rat, bool) {
	return tryParseWith(f, text, from, to, readRat[[]byte])
}

// ValidBytes reports whether [RationalFormat.ParseBytes] reads a text. It makes no error and builds
// no value.
func (f *RationalFormat) ValidBytes(text []byte, from, to int) bool {
	return validWith(f, text, from, to, readRat[[]byte])
}

// ParseStringBytes answers the text as it is where [RationalFormat.ParseBytes] reads it, and
// refuses it as that read does.
func (f *RationalFormat) ParseStringBytes(text []byte, from, to int) (string, error) {
	return parseStringWith(f, text, from, to, readRat[[]byte], refuseRational[[]byte])
}

// TryParseStringBytes is [RationalFormat.ParseStringBytes] that answers false in place of an error.
func (f *RationalFormat) TryParseStringBytes(text []byte, from, to int) (string, bool) {
	return tryParseStringWith(f, text, from, to, readRat[[]byte])
}
