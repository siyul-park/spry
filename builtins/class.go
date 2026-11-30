package builtins

import "strings"

// Class describes a Python class of a program. Instances are minivm structs
// whose field 0 is the class ID (ADR 0013); ID indexes the class table.
type Class struct {
	Name   string
	Module string
	// Text is set on a class with a __str__ or a __repr__ of its own, which
	// the host cannot call.
	Text bool
	// Eq is set on a class with an __eq__ of its own, which the host cannot
	// call either.
	Eq     bool
	ID     int
	Bases  []int
	Fields []Field
}

// Field is a field of a Class in prefix layout; Type is an SSA type in its
// text syntax (docs/ssa.md).
type Field struct {
	Name string
	Type string
}

// Signature is the type of a function. Every element is an SSA type in its
// text syntax, such as `int`, `str` or `list<str>`; `none` is the unit result.
type Signature struct {
	Params []string
	Result string
}

// Tuple is a Python tuple copied out of the VM.
type Tuple []any

// Equal reports whether s and o have the same parameters and result.
func (s Signature) Equal(o Signature) bool {
	if s.Result != o.Result || len(s.Params) != len(o.Params) {
		return false
	}
	for i, p := range s.Params {
		if p != o.Params[i] {
			return false
		}
	}
	return true
}

// String formats s as `func(P1,P2) -> R`, as the IR prints function types.
func (s Signature) String() string {
	return "func(" + strings.Join(s.Params, ",") + ") -> " + s.Result
}
