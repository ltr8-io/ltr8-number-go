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

// A scanner reads a text by the rules of the hub's ABNF, conformance/cases/README.md there, a
// method a rule. Each takes a byte only where some text of the rule has that byte there, and answers
// whether the rule is complete. So where a scanner stops is the index of a refusal.
type scanner[T string | []byte] struct {
	options GrammarOptions
	text    T
	pos     int
}

func (s *scanner[T]) take(c byte) bool {
	if s.pos < len(s.text) && s.text[s.pos] == c {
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

func (s *scanner[T]) digit(radix byte) bool {
	if s.pos == len(s.text) {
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
	if c >= radix {
		return false
	}
	s.pos++
	return true
}

func (s *scanner[T]) digits(radix byte) (span, bool) {
	from := s.pos
	if !s.digit(radix) {
		return span{}, false
	}
	return s.moreDigits(from, radix)
}

func (s *scanner[T]) moreDigits(from int, radix byte) (span, bool) {
	for {
		separated := s.options.AllowSeparators && s.take('_')
		if !s.digit(radix) {
			return span{from, s.pos}, !separated
		}
	}
}

func (s *scanner[T]) natural() (span, bool) {
	if from := s.pos; s.take('0') {
		return span{from, s.pos}, true
	}
	return s.digits(10)
}

func (s *scanner[T]) sign(plus bool) span {
	from := s.pos
	if !s.take('-') && plus {
		s.take('+')
	}
	return span{from, s.pos}
}

func (s *scanner[T]) lead() span { return s.sign(s.options.AllowPlusSign) }

// Fraction and exponent, both optional, after the digits before a point.
func (s *scanner[T]) decimalTail(p *parts) bool {
	if s.take('.') {
		return s.fraction(p)
	}
	return s.decimalExponent(p)
}

func (s *scanner[T]) fraction(p *parts) (ok bool) {
	p.kind = KindFloat
	p.fraction, ok = s.digits(10)
	return ok && s.decimalExponent(p)
}

func (s *scanner[T]) decimalExponent(p *parts) (ok bool) {
	if !s.take('e') && !s.take('E') {
		return true
	}
	p.kind = KindFloat
	p.exponentSign = s.sign(true)
	p.exponent, ok = s.digits(10)
	return ok
}

func (s *scanner[T]) number() (p parts, ok bool) {
	p.sign = s.lead()
	if (s.options.AllowLeadingPoint || s.options.AllowSpecialValues) && s.take('.') {
		return p, s.afterLeadingPoint(&p)
	}
	p.kind = KindInteger
	if p.digits, ok = s.natural(); !ok {
		return p, false
	}
	if s.options.AllowRadixPrefixes && s.text[p.digits.from] == '0' {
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
			p.digits, ok = s.digits(radix)
			return p, ok
		}
	}
	return p, s.decimalTail(&p)
}

func (s *scanner[T]) afterLeadingPoint(p *parts) bool {
	if s.options.AllowSpecialValues {
		if p.sign.from == p.sign.to && s.take('n') {
			p.kind = KindNaN
			return s.takeAll("an")
		}
		if s.take('i') {
			p.kind = KindInfinity
			return s.takeAll("nf") && (!s.take('i') || s.takeAll("nity"))
		}
	}
	return s.options.AllowLeadingPoint && s.fraction(p)
}

func (s *scanner[T]) hexFloat() (p parts, ok bool) {
	p.kind = kindHexFloat
	p.sign = s.lead()
	if !s.takeAll("0x") {
		return p, false
	}
	point := s.take('.')
	if !point {
		if p.digits, ok = s.digits(16); !ok {
			return p, false
		}
		point = s.take('.')
	}
	if point {
		if p.fraction, ok = s.digits(16); !ok {
			return p, false
		}
	}
	if !s.take('p') && !s.take('P') {
		return p, false
	}
	p.exponentSign = s.sign(true)
	p.exponent, ok = s.digits(10)
	return p, ok
}

func (s *scanner[T]) rational() (f RationalForm, ok bool) {
	f.sign = s.lead()
	if f.numerator, ok = s.natural(); !ok || !s.take('/') {
		return f, false
	}
	if s.pos < len(s.text) && s.text[s.pos] == '0' {
		return f, false
	}
	f.denominator, ok = s.digits(10)
	return f, ok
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
	f.imaginarySign = s.sign(true)
	if f.imaginarySign.from == f.imaginarySign.to {
		return f, false
	}
	f.imaginary, ok = s.magnitude()
	return f, ok && s.unit()
}

func (s *scanner[T]) unit() bool { return s.take('i') || s.take('j') }

func (s *scanner[T]) magnitude() (span, bool) {
	from := s.pos
	var p parts
	var ok bool
	if s.options.AllowLeadingPoint && s.take('.') {
		ok = s.fraction(&p)
	} else if _, ok = s.natural(); ok {
		ok = s.decimalTail(&p)
	}
	return span{from, s.pos}, ok
}

// Why a text is refused where the scanner stopped.
func (s *scanner[T]) refusal() error {
	if s.pos == len(s.text) {
		return &SyntaxError{ReasonEnd, s.pos}
	}
	return &SyntaxError{ReasonCharacter, s.pos}
}

// The answer for a whole text, given whether the rule read is complete.
func (s *scanner[T]) whole(complete bool) error {
	if complete && s.pos == len(s.text) {
		return nil
	}
	return s.refusal()
}
