package number

// A span is a part of a text, from its first byte to the one after its last.
type span struct{ from, to int }

// The parts of a number as written. One that is not written is empty.
type parts struct {
	kind         Kind
	sign         span
	digits       span
	fraction     span
	exponentSign span // Where it is empty, it still stands after the exponent's letter.
	exponent     span
}

// A text is what a read takes: a string, or the octets of one. A read judges octets where they
// are, with no copy.
type text interface{ string | []byte }

// A scanner reads a text by the rules of the hub's ABNF, conformance/cases/README.md there, a
// method a rule. Each takes a byte only where some text of the rule has that byte there, and
// answers whether the rule is complete. So where a scanner stops is the index of a refusal. It
// reads from pos to end, and every index counts from the start of the whole text.
type scanner[T text] struct {
	r    *rules
	text T
	pos  int
	end  int
	// Whether the scanner stopped where only a bound on digits stopped it: the grammar with no
	// bound would have read on, so a scan does not end there.
	bounded bool
}

func scannerOf[T text](r *rules, text T, from, to int) scanner[T] {
	return scanner[T]{r: r, text: text, pos: from, end: to}
}

func (s *scanner[T]) peek(c byte) bool { return s.pos < s.end && s.text[s.pos] == c }

func (s *scanner[T]) take(c byte) bool {
	if s.peek(c) {
		s.pos++
		return true
	}
	return false
}

func (s *scanner[T]) takeAll(word string) bool {
	for i := range len(word) {
		if !s.take(word[i]) {
			return false
		}
	}
	return true
}

// Whether the byte at the scanner is a digit of the radix.
func (s *scanner[T]) isDigit(radix byte) bool {
	if s.pos == s.end {
		return false
	}
	c := s.text[s.pos]
	switch {
	case '0' <= c && c <= '9':
		c -= '0'
	case 'a' <= c && c <= 'f':
		c -= 'a' - 10
	case 'A' <= c && c <= 'F':
		c -= 'A' - 10
	default:
		return false
	}
	return c < radix
}

func (s *scanner[T]) digit(radix byte) bool {
	if s.isDigit(radix) {
		s.pos++
		return true
	}
	return false
}

// digits reads DIGIT *(sep DIGIT) of the radix, of at most budget digits where budget is above 0.
// Where the budget is spent and the grammar with no bound would read on, a digit or a separator,
// the run ends complete there, and the scanner is bounded. It answers the run and its count of
// digits.
func (s *scanner[T]) digits(radix byte, budget int64) (span, int64, bool) {
	from := s.pos
	if !s.digit(radix) {
		return span{}, 0, false
	}
	count := int64(1)
	for {
		if budget > 0 && count == budget &&
			(s.isDigit(radix) || s.r.separators && s.peek('_')) {
			s.bounded = true
			return span{from, s.pos}, count, true
		}
		separated := s.r.separators && s.take('_')
		if !s.digit(radix) {
			return span{from, s.pos}, count, !separated
		}
		count++
	}
}

// natural reads RFC 8259's int without its sign: "0", or digits with no zero before them, and with
// AllowLeadingZeros any run of digits.
func (s *scanner[T]) natural(budget int64) (span, int64, bool) {
	if s.r.zeros {
		return s.digits(10, budget)
	}
	if from := s.pos; s.take('0') {
		return span{from, s.pos}, 1, true
	}
	return s.digits(10, budget)
}

func (s *scanner[T]) sign(plus bool) span {
	from := s.pos
	if !s.take('-') && plus {
		s.take('+')
	}
	return span{from, s.pos}
}

func (s *scanner[T]) lead() span { return s.sign(s.r.plus) }

// Whether an exponent's letter is at the scanner, and the grammar reads an exponent.
func (s *scanner[T]) atExponent() bool { return !s.r.noExponent && (s.peek('e') || s.peek('E')) }

// Fraction and exponent, both optional, after the digits before a point.
func (s *scanner[T]) decimalTail(p *parts, budget int64) bool {
	if s.take('.') {
		return s.fraction(p, budget)
	}
	return s.decimalExponent(p)
}

func (s *scanner[T]) fraction(p *parts, budget int64) (ok bool) {
	p.kind = KindFloat
	if p.fraction, _, ok = s.digits(10, budget); !ok || s.bounded {
		return ok
	}
	return s.decimalExponent(p)
}

func (s *scanner[T]) decimalExponent(p *parts) (ok bool) {
	if !s.atExponent() {
		return true
	}
	s.pos++
	p.kind = KindFloat
	p.exponentSign = s.sign(true)
	p.exponent, _, ok = s.digits(10, 0)
	return ok
}

// number reads a number of the grammar, its runs held to the bounds on digits.
func (s *scanner[T]) number() (p parts, ok bool) {
	p.sign = s.lead()
	if (s.r.point || s.r.special) && s.take('.') {
		return p, s.afterLeadingPoint(&p)
	}
	p.kind = KindInteger
	var count int64
	if p.digits, count, ok = s.natural(s.r.maxInteger); !ok || s.bounded {
		return p, ok
	}
	// A prefix is "0x", "0o" or "0b" alone at the number's start, after its sign.
	if s.r.radix && p.digits.to-p.digits.from == 1 && s.text[p.digits.from] == '0' {
		radix := byte(0)
		switch {
		case s.take('x'):
			radix = 16
		case s.take('o'):
			radix = 8
		case s.take('b'):
			radix = 2
		}
		if radix != 0 {
			p.kind = KindBasedInteger
			p.digits, _, ok = s.digits(radix, 0)
			return p, ok
		}
	}
	if limit := s.r.maxDecimalInteger; limit > 0 && count > limit && (s.peek('.') || s.atExponent()) {
		s.bounded = true
		return p, true
	}
	return p, s.decimalTail(&p, s.r.maxFraction)
}

func (s *scanner[T]) afterLeadingPoint(p *parts) bool {
	if s.r.special {
		if p.sign.from == p.sign.to && s.take('n') {
			p.kind = KindNaN
			return s.takeAll("an")
		}
		if s.take('i') {
			p.kind = KindInfinity
			return s.takeAll("nf") && (!s.take('i') || s.takeAll("nity"))
		}
	}
	return s.r.point && s.fraction(p, s.r.maxFraction)
}

func (s *scanner[T]) hexFloat() (p parts, ok bool) {
	p.kind = kindHexFloat
	p.sign = s.lead()
	if !s.takeAll("0x") {
		return p, false
	}
	point := s.take('.')
	if !point {
		if p.digits, _, ok = s.digits(16, 0); !ok {
			return p, false
		}
		point = s.take('.')
	}
	if point {
		if p.fraction, _, ok = s.digits(16, 0); !ok {
			return p, false
		}
	}
	if !s.take('p') && !s.take('P') {
		return p, false
	}
	p.exponentSign = s.sign(true)
	p.exponent, _, ok = s.digits(10, 0)
	return p, ok
}

func (s *scanner[T]) rational() (f RationalForm, ok bool) {
	f.sign = s.lead()
	if f.numerator, _, ok = s.natural(0); !ok || !s.take('/') {
		return f, false
	}
	if !s.r.zeros {
		if s.peek('0') {
			return f, false
		}
		f.denominator, _, ok = s.digits(10, 0)
		return f, ok
	}
	from := s.pos
	if f.denominator, _, ok = s.digits(10, 0); !ok {
		return f, false
	}
	// A whole run of zeros alone is refused at its start, its fault being of no one digit.
	for i := f.denominator.from; i < f.denominator.to; i++ {
		if c := s.text[i]; c != '0' && c != '_' {
			return f, true
		}
	}
	s.pos = from
	return f, false
}

func (s *scanner[T]) complex() (f ComplexForm, ok bool) {
	f.imaginarySign = s.lead()
	if f.imaginary, ok = s.magnitude(); !ok {
		return f, false
	}
	if s.unit() {
		return f, true
	}
	f.realSign, f.real = f.imaginarySign, f.imaginary
	f.imaginarySign, f.imaginary = span{}, span{}
	sign := s.sign(true)
	if sign.from == sign.to {
		// A real alone, a complex number whose imaginary part is zero.
		return f, true
	}
	f.imaginarySign = sign
	f.imaginary, ok = s.magnitude()
	return f, ok && s.unit()
}

func (s *scanner[T]) unit() bool { return s.take('i') || s.take('j') }

// magnitude reads a part of a complex number, which no bound on digits holds.
func (s *scanner[T]) magnitude() (span, bool) {
	from := s.pos
	var p parts
	var ok bool
	if s.r.point && s.take('.') {
		ok = s.fraction(&p, 0)
	} else if _, _, ok = s.natural(0); ok {
		ok = s.decimalTail(&p, 0)
	}
	return span{from, s.pos}, ok
}

// Why a text is refused where the scanner stopped.
func (s *scanner[T]) refusal() *SyntaxError {
	if s.pos == s.end {
		return &SyntaxError{ReasonEnd, s.pos}
	}
	return &SyntaxError{ReasonCharacter, s.pos}
}

// Where and why a text is refused, as a refusal and not an error, so that a check makes none.
func (s *scanner[T]) stop() (Reason, int) {
	if s.pos == s.end {
		return ReasonEnd, s.pos
	}
	return ReasonCharacter, s.pos
}

// The special value that the text from to to is whole, which the grammar with AllowSpecialValues,
// every other option as it is, reads; and "" where it is none.
func specialWhole[T text](r *rules, text T, from, to int) Kind {
	on := *r
	on.special = true
	s := scannerOf(&on, text, from, to)
	if p, ok := s.number(); ok && s.pos == to && (p.kind == KindNaN || p.kind == KindInfinity) {
		return p.kind
	}
	return ""
}

// The reason that a special value whole is refused for, of a read that the grammar refuses it to.
func specialReason(kind Kind) Reason {
	if kind == KindNaN {
		return ReasonNaN
	}
	return ReasonInfinity
}
