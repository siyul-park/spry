package interp

import (
	"errors"
	"fmt"

	"github.com/siyul-park/minivm/instr"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/token"
)

// Program is the artifact the compiler produces: a minivm program with the
// tables that give it Python meaning (ADR 0013, ADR 0014). It is read-only
// after NewProgram, and New links a copy of it, so one Program may back
// several interpreters.
type Program struct {
	Funcs   []Func           // one per function constant (ADR 0014)
	Sources []Source         // source map, indexed by source ID - 1
	Classes []builtins.Class // class descriptors, indexed by class ID
	Imports []Import         // placeholder constants bound at link time
	Exports []Export         // functions callable by name

	code *program.Program
}

// Func describes one function constant of the minivm program.
type Func struct {
	Const    int // constant index of the function; -1 for the top-level code
	Name     string
	QualName string
	Module   string
	File     string
	Line     int     // co_firstlineno
	Locals   []Local // unoptimized code only
	Labels   []Label // unoptimized code only
}

// Source is the source range of one SSA instruction (ADR 0014).
type Source struct {
	Func     int // index into Program.Funcs
	Pos, End token.Position
	Trap     Trap // the exception a VM trap at this site stands for
}

// Local names the local slot that holds a Python variable.
type Local struct {
	Name string
	Slot int
}

// Label names an SSA block by the ip of its first instruction.
type Label struct {
	Name string
	IP   int
}

// Import is a placeholder function constant that New binds to the function
// named Name of Module with signature Type.
type Import struct {
	Const        int
	Module, Name string
	Type         builtins.Signature
}

// Export is a function constant callable by Module and Name. Params names the
// parameters, one per parameter of Type, for the errors of a call.
type Export struct {
	Const        int
	Module, Name string
	Params       []string
	Type         builtins.Signature
}

// Trap is the Python exception a VM trap stands for at a source site, so that
// trap translation does not guess from the trap code alone (ADR 0013).
type Trap uint8

// Traps. The message of each is CPython 3.14's.
const (
	TrapNone         Trap = iota
	TrapZeroDivision      // ZeroDivisionError: division by zero
	TrapZeroPower         // ZeroDivisionError: zero to a negative power
	TrapListIndex         // IndexError: list index out of range
	TrapListAssign        // IndexError: list assignment index out of range
	TrapTupleIndex        // IndexError: tuple index out of range
	TrapStrIndex          // IndexError: string index out of range
	TrapBytesIndex        // IndexError: index out of range
	TrapPopEmpty          // IndexError: pop from empty list
	TrapKey               // KeyError, without a message
)

// ErrProgram reports an artifact whose tables do not match its minivm
// program.
var ErrProgram = errors.New("interp: invalid program")

// NewProgram assembles the artifact for code. It checks that every Func,
// Import and Export names a function constant, that imports and exports have
// the minivm function type of their signature, and that every source ID in a
// position table names a Source.
func NewProgram(code *program.Program, funcs []Func, sources []Source, classes []builtins.Class, imports []Import, exports []Export) (*Program, error) {
	if code == nil {
		return nil, fmt.Errorf("%w: no code", ErrProgram)
	}
	p := &Program{Funcs: funcs, Sources: sources, Classes: classes, Imports: imports, Exports: exports, code: code}
	if err := p.validate(); err != nil {
		return nil, err
	}
	return p, nil
}

// Position resolves the instruction at ip of the function Funcs[fn]. The Func
// is returned whenever fn is valid; ok reports whether a Source covers ip.
func (p *Program) Position(fn, ip int) (Func, Source, bool) {
	if fn < 0 || fn >= len(p.Funcs) {
		return Func{}, Source{}, false
	}
	f := p.Funcs[fn]
	id := instr.Find(p.positions(f), ip)
	if id == 0 || int(id) > len(p.Sources) {
		return f, Source{}, false
	}
	return f, p.Sources[id-1], true
}

// qualified is the module-qualified name of f.
func (f Func) qualified() string {
	name := f.QualName
	if f.Module != "" {
		name = f.Module + "." + name
	}
	return name
}

func (p *Program) validate() error {
	seen := map[int]bool{}
	for i, f := range p.Funcs {
		if f.Const != -1 && p.function(f.Const) == nil {
			return fmt.Errorf("%w: func %d: constant %d is not a function", ErrProgram, i, f.Const)
		}
		if seen[f.Const] {
			return fmt.Errorf("%w: func %d: constant %d described twice", ErrProgram, i, f.Const)
		}
		seen[f.Const] = true
	}
	for i, s := range p.Sources {
		if s.Func < 0 || s.Func >= len(p.Funcs) {
			return fmt.Errorf("%w: source %d: no func %d", ErrProgram, i+1, s.Func)
		}
	}
	if err := p.validatePositions("top-level code", p.code.Positions); err != nil {
		return err
	}
	for i, c := range p.code.Constants {
		if fn, ok := c.(*types.Function); ok {
			if err := p.validatePositions(fmt.Sprintf("constant %d", i), fn.Positions); err != nil {
				return err
			}
		}
	}
	for _, imp := range p.Imports {
		if err := p.validateBinding("import", imp.Const, imp.Module, imp.Name, imp.Type); err != nil {
			return err
		}
	}
	for _, exp := range p.Exports {
		if err := p.validateBinding("export", exp.Const, exp.Module, exp.Name, exp.Type); err != nil {
			return err
		}
		if len(exp.Params) != len(exp.Type.Params) {
			return fmt.Errorf("%w: export %s.%s: %d parameter names for %d parameters", ErrProgram, exp.Module, exp.Name, len(exp.Params), len(exp.Type.Params))
		}
	}
	return nil
}

func (p *Program) validatePositions(where string, positions []instr.Position) error {
	for _, pos := range positions {
		if int(pos.Source) > len(p.Sources) {
			return fmt.Errorf("%w: %s: source %d is not in the source map", ErrProgram, where, pos.Source)
		}
	}
	return nil
}

func (p *Program) validateBinding(kind string, c int, module, name string, sig builtins.Signature) error {
	fn := p.function(c)
	if fn == nil {
		return fmt.Errorf("%w: %s %s.%s: constant %d is not a function", ErrProgram, kind, module, name, c)
	}
	want, err := builtins.FunctionType(sig)
	if err != nil {
		return fmt.Errorf("%w: %s %s.%s: %w", ErrProgram, kind, module, name, err)
	}
	if !fn.Typ.Equals(want) {
		return fmt.Errorf("%w: %s %s.%s: constant %d is %s, want %s", ErrProgram, kind, module, name, c, fn.Typ, want)
	}
	return nil
}

func (p *Program) positions(f Func) []instr.Position {
	if f.Const == -1 {
		return p.code.Positions
	}
	if fn := p.function(f.Const); fn != nil {
		return fn.Positions
	}
	return nil
}

func (p *Program) function(c int) *types.Function {
	if c < 0 || c >= len(p.code.Constants) {
		return nil
	}
	fn, _ := p.code.Constants[c].(*types.Function)
	return fn
}
