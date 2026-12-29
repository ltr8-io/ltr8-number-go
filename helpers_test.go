package number_test

// The helpers the package's tests share.

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"

	number "ltr8.io/number"
)

// must is the value of a call that the test holds to succeed.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

func second[V any](_ V, ok bool) bool { return ok }

func bits64(v float64) string { return fmt.Sprintf("%016x", math.Float64bits(v)) }
func bits32(v float32) string { return fmt.Sprintf("%08x", math.Float32bits(v)) }

// decimalOf is the Decimal a decimal text writes, of any exponent, read without a format.
func decimalOf(text string) (number.Decimal, error) {
	digits, power, _ := strings.Cut(strings.ToLower(text), "e")
	whole, fraction, _ := strings.Cut(digits, ".")
	unscaled, ok := new(big.Int).SetString(whole+fraction, 10)
	if !ok {
		return number.Decimal{}, fmt.Errorf("a bound %q", text)
	}
	exponent := 0
	if power != "" {
		var err error
		if exponent, err = strconv.Atoi(power); err != nil {
			return number.Decimal{}, err
		}
	}
	return number.NewDecimalFromBigInt(unscaled, int32(exponent-len(fraction))), nil
}
