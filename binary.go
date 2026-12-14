package number

import (
	"cmp"
	"math"
	"math/big"
)

// A binary is the exact value of a hexadecimal float, significand × 2^exponent. It is judged as it
// is, since a Decimal of "0x1p-40000" has 28,000 digits.
type binary struct {
	significand *big.Int
	exponent    int64
}

func (f Form) binary() binary {
	fraction := withoutSeparators(f.Fraction())
	significand, _ := new(big.Int).SetString(withoutSeparators(f.Digits())+fraction, 16)
	if f.Sign() == "-" {
		significand.Neg(significand)
	}
	return binary{significand, f.farExponent() - 4*int64(len(fraction))}
}

// Cmp is as [Decimal.Cmp] is.
func (v binary) Cmp(other Decimal) int {
	sign := v.significand.Sign()
	if order := cmp.Compare(sign, other.Sign()); order != 0 || sign == 0 {
		return order
	}
	// Most are told apart by where their digits open, whatever the exponents. Those that are not are
	// near each other, so that no exponent is much greater than the bound's own digits call for.
	size, otherSize := new(big.Int).Abs(v.significand), integerOf(other.digits)
	top := float64(int64(size.BitLen()) + v.exponent)
	otherTop := float64(int64(len(other.digits)) + other.exponent)
	const bitsOfTen = math.Ln10 / math.Ln2
	switch {
	case top-1 > otherTop*bitsOfTen:
		return sign
	case top < (otherTop-1)*bitsOfTen:
		return -sign
	}
	raise := func(base, power int64, side, otherSide *big.Int) {
		if power < 0 {
			side, power = otherSide, -power
		}
		side.Mul(side, new(big.Int).Exp(big.NewInt(base), big.NewInt(power), nil))
	}
	raise(2, v.exponent, size, otherSize)
	raise(10, other.exponent, otherSize, size)
	return sign * size.Cmp(otherSize)
}

// As [Decimal.isMultipleOf] is.
func (v binary) isMultipleOf(step Decimal) bool {
	if v.significand.Sign() == 0 {
		return true
	}
	// Over the step's power of ten, the value is rest × 2^twos × 5^fives. A power below zero has to
	// divide rest, and one above is reduced by the step's digits.
	rest, twos, fives := new(big.Int).Set(v.significand), v.exponent-step.exponent, -step.exponent
	if twos < 0 {
		if int64(rest.TrailingZeroBits()) < -twos {
			return false
		}
		rest.Rsh(rest, uint(-twos))
		twos = 0
	}
	if fives < 0 {
		divisor, left := new(big.Int).Exp(big.NewInt(5), big.NewInt(-fives), nil), new(big.Int)
		if rest.QuoRem(rest, divisor, left); left.Sign() != 0 {
			return false
		}
		fives = 0
	}
	modulus := integerOf(step.digits)
	reduced := func(base, power int64) *big.Int {
		return new(big.Int).Exp(big.NewInt(base), big.NewInt(power), modulus)
	}
	rest.Mul(rest, reduced(2, twos))
	rest.Mul(rest, reduced(5, fives))
	return rest.Mod(rest, modulus).Sign() == 0
}
