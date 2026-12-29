package number

import (
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

// The judge of an overflow, asked before strconv so that no error is made, answers as strconv does,
// over texts at and about each width's least magnitude that rounds to an infinity.
func TestAnOverflowIsJudgedAsStrconvJudgesIt(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 11))
	f := mustFormat(NewFloatFormat(FloatOptions{MaxLength: figure(MaxLengthLimit), AllowHexFloats: true}))
	var texts []string
	for _, bitSize := range []int{64, 32} {
		edge := overflow64
		emax, precision := 1023, 53
		if bitSize == 32 {
			edge, emax, precision = overflow32, 127, 24
		}
		digits := edge.digits
		// The edge itself, and texts a digit about it, cut short and run long.
		for cut := 1; cut <= len(digits); cut++ {
			head := digits[:cut]
			exponent := len(digits) - cut
			for _, tail := range []string{"", "0", "1", "9", "0000000000001", "99999999"} {
				texts = append(texts, fmt.Sprintf("%s%se%d", head, tail, exponent-len(tail)))
			}
			last := head[cut-1]
			if last > '0' {
				texts = append(texts, fmt.Sprintf("%s%ce%d", head[:cut-1], last-1, exponent))
			}
			if last < '9' {
				texts = append(texts, fmt.Sprintf("%s%ce%d", head[:cut-1], last+1, exponent))
			}
		}
		for range 5000 {
			mantissa := r.Uint64N(1 << 62)
			texts = append(texts, fmt.Sprintf("%d.%de%d", mantissa%10, mantissa, (emax*30103)/100000-r.IntN(3)+1))
		}
		// In hexadecimal: the ones of the greatest float, and one more, at and about the greatest
		// power of two, with and without a leading point.
		for _, ones := range []int{precision - 1, precision, precision + 1, precision + 2} {
			bits := new(big.Int).Lsh(big.NewInt(1), uint(ones))
			bits.Sub(bits, big.NewInt(1))
			hex := bits.Text(16)
			for shift := -2; shift <= 2; shift++ {
				exponent := emax - (bits.BitLen() - 1) + shift
				texts = append(texts, fmt.Sprintf("0x%sp%d", hex, exponent),
					fmt.Sprintf("0x.%sp%d", hex, exponent+4*len(hex)),
					fmt.Sprintf("0x%s0p%d", hex, exponent-4),
					fmt.Sprintf("0x00%s.0p%d", hex, exponent))
			}
		}
		for range 5000 {
			texts = append(texts, fmt.Sprintf("0x1.%013xp%d", r.Uint64N(1<<52), emax-r.IntN(2)))
		}
	}
	checked := 0
	for _, bitSize := range []int{64, 32} {
		for _, text := range texts {
			p, flt := readNumber(&f.r, text, 0, len(text), strings.HasPrefix(text, "0x"))
			checked++
			if flt.kind != noFault {
				t.Fatalf("%q: %+v", text, flt)
			}
			value, _ := strconv.ParseFloat(text, bitSize)
			if got := overflows(text, len(text), p, bitSize); got != math.IsInf(value, 0) {
				t.Errorf("%q of %d bits: overflows is %v, and strconv reads %v", text, bitSize, got, value)
			}
		}
	}
	t.Logf("%d texts judged", checked)
}

// An integer is rounded to a float32 once, as math/big rounds it, on every platform.
func TestAnIntegerIsRoundedToAFloat32Once(t *testing.T) {
	r := rand.New(rand.NewPCG(13, 17))
	for i := range 200000 {
		m := r.Uint64() >> r.IntN(40)
		if i < 64 {
			m = 1<<63 | 1<<(i%40) | 1
		}
		want, _ := new(big.Float).SetUint64(m).Float32()
		if got := float32Of(m); got != want {
			t.Fatalf("%#x: %v, want %v", m, got, want)
		}
	}
}

// A step judged in 64 bits answers as it does through math/big, of values and steps of every number
// of digits that 64 bits hold and of exponents near and far apart.
func TestAStepIsJudgedIn64BitsAsThroughMathBig(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 8))
	digits := func() uint64 {
		n := r.Uint64N(20)
		v := r.Uint64N(pow10[n]) + 1
		if r.IntN(4) == 0 {
			v *= pow10[r.IntN(int(19-n)+1)] / pow10[r.IntN(1)] // Trailing zeros.
		}
		if r.IntN(8) == 0 {
			v = math.MaxUint64 - r.Uint64N(3)
		}
		return v
	}
	exact := func(n uint64, e int64, step Decimal) bool {
		value := NewDecimalFromBigInt(new(big.Int).SetUint64(n), 0)
		value.exponent = e
		if n == 0 {
			value.exponent = 0
		}
		// The path through math/big, past the one in 64 bits.
		digits, power := value.digits, value.exponent-step.exponent
		if power < 0 {
			var ok bool
			if digits, ok = value.dividedByTen(-power); !ok {
				return false
			}
			power = 0
		}
		modulus := integerOf(step.digits)
		tens := new(big.Int).Exp(big.NewInt(10), big.NewInt(power), modulus)
		rest := integerOf(digits)
		return rest.Mod(rest.Mul(rest, tens), modulus).Sign() == 0
	}
	for range 200000 {
		n, m := digits(), digits()
		if r.IntN(10) == 0 {
			n = 0
		}
		e, k := r.Int64N(60)-30, r.Int64N(60)-30
		if r.IntN(20) == 0 {
			e = r.Int64N(20000) - 10000
		}
		step := NewDecimalFromBigInt(new(big.Int).SetUint64(m), 0)
		step.exponent = k
		got, ok := multiple64(n, e, step)
		if !ok && len(step.digits) > 19 {
			continue // Through math/big.
		}
		if want := exact(n, e, step); !ok || got != want {
			t.Fatalf("%d × 10^%d over %d × 10^%d: %v, %v; want %v", n, e, m, k, got, ok, want)
		}
	}
}
