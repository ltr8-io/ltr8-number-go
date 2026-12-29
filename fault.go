package number

import "fmt"

// A fault is a refusal before an error is made of it, so that a check and a quiet read make none.
type fault struct {
	kind       faultKind
	reason     Reason // Of a syntax fault.
	index      int    // Of a syntax fault or a limit, -1 where a limit names none.
	constraint Constraint
	bound      int64 // Of a length, a size, a limit, or MaxIntegerDigits.
	digits     bool  // Of a length: the value's digits written out, which has no count.
	signed     bool  // Of a size.
	limit      Limit
	text       TextReason // Of a value that a write cannot spell.
}

type faultKind uint8

const (
	noFault faultKind = iota
	syntaxKind
	lengthKind
	sizeKind
	constraintKind
	limitKind
	unwritableKind
)

func syntaxFault(reason Reason, index int) fault {
	return fault{kind: syntaxKind, reason: reason, index: index}
}

func lengthFault(constraint Constraint, bound int64) fault {
	return fault{kind: lengthKind, constraint: constraint, bound: bound}
}

func constraintFault(constraint Constraint) fault {
	return fault{kind: constraintKind, constraint: constraint, bound: -1}
}

func limitFault(limit Limit, bound int64, index int) fault {
	return fault{kind: limitKind, limit: limit, bound: bound, index: index}
}

func sizeFault(s *IntegerSize) fault {
	return fault{kind: sizeKind, constraint: ConstraintSize, bound: s.Bits, signed: s.Signed}
}

// err is the library's own error of a fault, of which count is the length counted where it is one.
func (f fault) errCounted(count int64) error {
	switch f.kind {
	case syntaxKind:
		return &SyntaxError{Reason: f.reason, Index: f.index}
	case lengthKind:
		if f.digits {
			count = -1
		}
		return &ConstraintError{Constraint: f.constraint, Count: count, Bound: f.bound,
			Digits: f.digits}
	case sizeKind:
		return &ConstraintError{Constraint: ConstraintSize, Count: -1, Bound: f.bound,
			Signed: f.signed}
	case constraintKind:
		return &ConstraintError{Constraint: f.constraint, Count: -1, Bound: f.bound}
	case limitKind:
		return &LimitError{Limit: f.limit, Bound: f.bound, Index: f.index}
	case unwritableKind:
		return &TextError{Reason: f.text}
	}
	panic("number: no refusal")
}

// err is the library's own error of a fault that holds no length, or whose count is not known.
func (f fault) err() error { return f.errCounted(-1) }

// The count of a read's length fault, of the range read.
func readErr[T text](f fault, text T, from, to int) error {
	if f.kind == lengthKind && !f.digits {
		return f.errCounted(codePoints(text[from:to]))
	}
	return f.errCounted(-1)
}

// answered panics where a caller's refusal answers no error.
func answered(err error, refusal, method string) error {
	if err == nil {
		panic(fmt.Sprintf("number: the %s's %s answered a nil error", refusal, method))
	}
	return err
}

// What a read's refusal is handed: the very string read, or a copy of the octets to the range's
// end.
func handed[T text](text T, to int) string {
	if s, ok := any(text).(string); ok {
		return s
	}
	return string(text[:to])
}

// Panics where a range is out of order or past the text's length.
func checkRange(length, from, to int) {
	if from < 0 || to < from || to > length {
		panic(fmt.Sprintf("number: the range [%d, %d) is not within a text of %d octets", from, to,
			length))
	}
}
