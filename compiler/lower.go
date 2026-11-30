package compiler

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/siyul-park/minivm/instr"
	vmtypes "github.com/siyul-park/minivm/types"

	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/ssa"
)

// lowerer emits the code of one function.
type lowerer struct {
	u      *unit
	fn     *function
	f      *ssa.Function
	p      *plan
	fb     *vmtypes.FunctionBuilder
	srcs   []uint32 // the source ID of each emitted instruction
	cur    uint32
	srcOf  map[*ssa.Instr]uint32
	labels []instr.Label
	starts []int // index of the first instruction of each block
	cold   []func()
	temps  map[string]*scratchPool // scratch slots by type
	extra  []vmtypes.Type          // types of the scratch slots, in slot order
	nslots int
	end    instr.Label // the end of the top-level code, which cannot RETURN
	// slow marks the blocks that only run after an overflow edge, and inSlow
	// that the block being lowered is one.
	slow   map[*ssa.Block]bool
	inSlow bool
	// Exceptions (exception.go): the guard that covers the code being
	// lowered, the catch stubs, the protected ranges and the local that
	// holds the Error of each handler block.
	covered  *guard
	guards   map[guardKey]*guard
	stubs    []*guard
	ranges   []exceptionRange
	errSlots map[*ssa.Block]int
}

// genError is the panic value of an unsupported construct; Compile turns it
// into an error wrapping ErrGen.
type genError struct{ err error }

type copyPair struct {
	arg  ssa.Value
	slot int
}

// scratchPool is the scratch slots of one type: those of one instruction are
// taken in order and released by the next.
type scratchPool struct {
	slots []int
	used  int
}

// maxLocals is minivm's limit: a local operand is one byte.
const maxLocals = 256

// maxConst is the largest constant index a CONST_GET operand holds.
const maxConst = math.MaxUint16

// negatedCompare is the comparison that is true when the key is false, for
// the integer comparisons; floats have none because of NaN.
var negatedCompare = map[ssa.Op]ssa.Op{
	ssa.OpEq: ssa.OpNe, ssa.OpNe: ssa.OpEq,
	ssa.OpLt: ssa.OpGe, ssa.OpGe: ssa.OpLt,
	ssa.OpLe: ssa.OpGt, ssa.OpGt: ssa.OpLe,
}

func newLowerer(u *unit, fn *function) *lowerer {
	return &lowerer{u: u, fn: fn, f: fn.f, srcOf: map[*ssa.Instr]uint32{}, temps: map[string]*scratchPool{}}
}

func recoverGen(err *error) {
	switch r := recover().(type) {
	case nil:
	case genError:
		*err = r.err
	case error:
		if !errors.Is(r, ErrGen) {
			panic(r)
		}
		*err = r
	default:
		panic(r)
	}
}

func (l *lowerer) lower() {
	f := l.f
	l.p = schedule(f)
	l.nslots = len(f.Params) + len(l.p.types)
	typ := &vmtypes.FunctionType{Params: slices.Clone(l.fn.shell.Typ.Params), Returns: slices.Clone(l.fn.shell.Typ.Returns)}
	l.fb = vmtypes.NewFunctionBuilder(typ)
	l.end = l.fb.Label()
	l.labels = make([]instr.Label, len(f.Blocks))
	l.starts = make([]int, len(f.Blocks))
	for i := range f.Blocks {
		l.labels[i] = l.fb.Label()
	}
	l.slow = slowBlocks(f)
	if f.Generator {
		l.genPrologue()
	}
	for bi, b := range f.Blocks {
		l.fb.Bind(l.labels[bi])
		l.starts[bi] = len(l.srcs)
		l.inSlow = l.slow[b]
		for _, in := range b.Instrs {
			switch {
			case l.p.elided(in) && in.Except != nil && len(in.Succs) > 0:
				// An elided instruction that ended its block still falls to its successor.
				l.begin(in)
				l.edge(in.Succs[0])
				l.jump(in.Succs[0], bi)
			case !l.p.elided(in) && !l.p.sunk[in]:
				l.stmt(in, bi)
			}
		}
	}
	l.emitStubs()
	for i := 0; i < len(l.cold); i++ {
		l.cold[i]()
	}
	if l.top() {
		l.fb.Bind(l.end)
		l.emit(instr.NOP)
	}
	caps, err := captureTypes(f)
	if err != nil {
		gen("function %s: %v", qualified(f), err)
	}
	l.declareRanges()
	l.fb.Captures(caps...)
	l.fb.Locals(l.p.types...)
	l.fb.Locals(l.extra...)
	if l.nslots > maxLocals {
		gen("function %s needs %d locals, minivm allows %d", qualified(f), l.nslots, maxLocals)
	}
	built, err := l.fb.Build()
	if errors.Is(err, instr.ErrOffsetRange) {
		gen("function %s: a branch exceeds minivm's 16-bit offset (long branches are not implemented yet)", qualified(f))
	}
	if err != nil {
		gen("function %s: %v", qualified(f), err)
	}
	shell := l.fn.shell
	shell.Locals, shell.Captures, shell.Code, shell.Handlers = built.Locals, built.Captures, built.Code, built.Handlers
	var ips []int
	shell.Positions, ips = positions(built.Code, l.srcs)
	if l.u.cfg.level == 0 {
		l.debugInfo(ips)
	}
}

// debugInfo records the variable names and block labels of unoptimized code.
func (l *lowerer) debugInfo(ips []int) {
	for i, prm := range l.f.Params {
		if prm.Var != "" {
			l.fn.locals = append(l.fn.locals, interp.Local{Name: prm.Var, Slot: i})
		}
	}
	for _, b := range l.f.Blocks {
		for _, prm := range b.Params {
			if slot, ok := l.p.slots[prm]; ok && prm.Var != "" {
				l.fn.locals = append(l.fn.locals, interp.Local{Name: prm.Var, Slot: slot})
			}
		}
		for _, in := range b.Instrs {
			if slot, ok := l.p.slots[in]; ok && in.Var != "" {
				l.fn.locals = append(l.fn.locals, interp.Local{Name: in.Var, Slot: slot})
			}
		}
		if i := l.starts[b.Index]; i < len(ips) {
			l.fn.labels = append(l.fn.labels, interp.Label{Name: fmt.Sprintf("b%d", b.Index), IP: ips[i]})
		}
	}
}

// temp returns a scratch slot that holds an int word.
func (l *lowerer) temp() int {
	return l.scratch(vmtypes.TypeI64())
}

// scratch returns a scratch slot of type t; the slots of one instruction are
// released by the next.
func (l *lowerer) scratch(t vmtypes.Type) int {
	pool, ok := l.temps[t.String()]
	if !ok {
		pool = &scratchPool{}
		l.temps[t.String()] = pool
	}
	if pool.used == len(pool.slots) {
		pool.slots = append(pool.slots, l.nslots)
		l.extra = append(l.extra, t)
		l.nslots++
	}
	pool.used++
	return pool.slots[pool.used-1]
}

func (l *lowerer) stmt(in *ssa.Instr, bi int) {
	l.begin(in)
	switch in.Op {
	case ssa.OpRet:
		if l.f.Generator {
			l.genReturn(in)
			return
		}
		if len(in.Args) == 1 {
			l.push(in.Args[0])
		}
		if l.top() {
			l.br(l.end)
			return
		}
		l.emit(instr.RETURN)
	case ssa.OpJump:
		if l.p.thrown[in] {
			l.thrownJump(in)
		}
		l.edge(in.Succs[0])
		l.jump(in.Succs[0], bi)
	case ssa.OpBr:
		l.branch(in, bi)
	case ssa.OpUnreachable:
		l.emit(instr.UNREACHABLE)
	case ssa.OpAddOvf, ssa.OpSubOvf, ssa.OpMulOvf, ssa.OpNegOvf, ssa.OpInt2I64Ovf:
		l.checked(in, bi)
	case ssa.OpRaise:
		l.raise(in)
	case ssa.OpReraise:
		l.reraise(in)
	case ssa.OpUnpack:
		l.unwind(in, bi, func() { l.unpack(in) })
	case ssa.OpLandingPad:
		l.landingPad(in, l.f.Blocks[bi])
		l.store(in)
	default:
		l.unwind(in, bi, func() {
			l.value(in)
			l.store(in)
		})
	}
}

// unwind lowers an instruction that may carry an exception edge.
func (l *lowerer) unwind(in *ssa.Instr, bi int, body func()) {
	if in.Except == nil {
		body()
		return
	}
	l.guarded(in, bi, body)
}

// top reports whether the function is the program's top-level code.
func (l *lowerer) top() bool {
	return l.fn == l.u.entry
}

// begin makes in the source of the instructions that follow.
func (l *lowerer) begin(in *ssa.Instr) {
	l.cur = l.source(in)
	for _, pool := range l.temps {
		pool.used = 0
	}
}

// store takes the result of in off the stack.
func (l *lowerer) store(in *ssa.Instr) {
	if !hasValue(in.Typ) {
		if pushesNone(in.Op) {
			l.emit(instr.DROP)
		}
		return
	}
	if slot, ok := l.p.slots[in]; ok {
		l.emit(instr.LOCAL_SET, uint64(slot))
		return
	}
	l.emit(instr.DROP)
}

// pushesNone reports whether an instruction of type none still leaves its
// null on the stack: a read of a storage that holds an any word.
func pushesNone(op ssa.Op) bool {
	switch op {
	case ssa.OpLoadGlobal, ssa.OpDynCall, ssa.OpDynGetAttr, ssa.OpDynBinOp:
		return true
	}
	return false
}

func (l *lowerer) branch(in *ssa.Instr, bi int) {
	t, f := in.Succs[0], in.Succs[1]
	copies := len(l.copies(t)) > 0 || len(l.copies(f)) > 0
	switch {
	case !copies && f.Block.Index == bi+1:
		l.push(in.Args[0])
		l.brIf(l.labels[t.Block.Index])
	case !copies && t.Block.Index == bi+1:
		if !l.pushNegated(in.Args[0]) {
			l.push(in.Args[0])
			l.emit(instr.I32_EQZ)
		}
		l.brIf(l.labels[f.Block.Index])
	case !copies:
		l.push(in.Args[0])
		l.brIf(l.labels[t.Block.Index])
		l.br(l.labels[f.Block.Index])
	default:
		taken := l.fb.Label()
		l.push(in.Args[0])
		l.brIf(taken)
		l.edge(f)
		l.br(l.labels[f.Block.Index])
		l.fb.Bind(taken)
		l.edge(t)
		l.jump(t, bi)
	}
}

// pushNegated leaves not v on the stack when v is a narrowed integer
// comparison that is lowered in place: the opposite comparison is one
// instruction where i32.eqz after it is two once minivm lifts it.
func (l *lowerer) pushNegated(v ssa.Value) bool {
	in, ok := resolve(v).(*ssa.Instr)
	if !ok || !l.p.sunk[in] {
		return false
	}
	neg, ok := negatedCompare[in.Op]
	if !ok {
		return false
	}
	m, ok := l.narrowed(in)
	if !ok {
		return false
	}
	saved := l.cur
	l.cur = l.source(in)
	l.push(in.Args[0])
	l.push(in.Args[1])
	l.emit(m.cmp[neg])
	l.cur = saved
	return true
}

func (l *lowerer) brIf(target instr.Label) {
	l.fb.BrIf(target)
	l.srcs = append(l.srcs, l.cur)
}

func (l *lowerer) jump(e ssa.Edge, bi int) {
	if e.Block.Index != bi+1 {
		l.br(l.labels[e.Block.Index])
	}
}

func (l *lowerer) br(target instr.Label) {
	l.fb.Br(target)
	l.srcs = append(l.srcs, l.cur)
}

// edge assigns the block parameters of the target: every argument is read
// before any parameter is written, so the copy is parallel.
func (l *lowerer) edge(e ssa.Edge) {
	cs := l.copies(e)
	for _, c := range cs {
		l.push(c.arg)
	}
	for i := len(cs) - 1; i >= 0; i-- {
		l.emit(instr.LOCAL_SET, uint64(cs[i].slot))
	}
}

// copies lists the block-parameter assignments an edge makes, leaving out
// parameters nothing reads and those already in place.
func (l *lowerer) copies(e ssa.Edge) []copyPair {
	var out []copyPair
	for i, prm := range e.Block.Params {
		slot, ok := l.p.slots[prm]
		if !ok {
			continue
		}
		arg := resolve(e.Args[i])
		if s, ok := l.p.slots[arg]; ok && s == slot {
			continue
		}
		out = append(out, copyPair{arg, slot})
	}
	return out
}

// push leaves the value of v on the operand stack.
func (l *lowerer) push(v ssa.Value) {
	switch v := resolve(v).(type) {
	case *ssa.Const:
		l.pushConst(v)
	case *ssa.Param:
		if i, ok := l.captureIndex(v); ok {
			l.emit(instr.UPVAL_GET, uint64(i))
			return
		}
		if v.Typ.Kind == ssa.KindNone && !hasValue(v.Typ) {
			if _, ok := l.p.slots[v]; !ok {
				l.emit(instr.REF_NULL)
				return
			}
		}
		slot, ok := l.p.slots[v]
		if !ok {
			gen("%s: parameter %%%s has no storage", qualified(l.f), v.Name)
		}
		l.emit(instr.LOCAL_GET, uint64(slot))
	case *ssa.Instr:
		if _, ok := bareClosure(v); ok {
			l.makeClosure(v)
			return
		}
		if l.p.sunk[v] {
			saved := l.cur
			l.cur = l.source(v)
			l.value(v)
			l.cur = saved
			return
		}
		slot, ok := l.p.slots[v]
		if !ok && v.Typ.Kind == ssa.KindNone {
			l.emit(instr.REF_NULL) // the unit an instruction left behind is None
			return
		}
		if !ok {
			l.unsupported(v, "value")
		}
		l.emit(instr.LOCAL_GET, uint64(slot))
	}
}

func (l *lowerer) source(in *ssa.Instr) uint32 {
	if id, ok := l.srcOf[in]; ok {
		return id
	}
	id := l.u.sourceAt(l.fn.index, l.f, in)
	l.srcOf[in] = id
	return id
}

func (l *lowerer) unsupported(in *ssa.Instr, what string) {
	gen("%s: %s (%s) is not supported yet", qualified(l.f), in.Op, what)
}

func (l *lowerer) pushConst(c *ssa.Const) {
	if c.Undef {
		if c.Why != "" {
			gen("%s: %s", qualified(l.f), c.Why)
		}
		switch c.Typ.Kind {
		case ssa.KindF64:
			l.emit(instr.F64_CONST, 0)
		case ssa.KindI1:
			l.pushBool(false)
		case ssa.KindStr:
			l.constGet(vmtypes.String(""))
		case ssa.KindInt, ssa.KindI64:
			l.emit(instr.I64_CONST, 0)
		case ssa.KindI32:
			l.emit(instr.I32_CONST, 0)
		default:
			l.emit(instr.REF_NULL)
		}
		return
	}
	switch v := c.Value.(type) {
	case ast.Int:
		switch {
		case c.Typ.Kind == ssa.KindI32:
			machine32.konstOf(l, v.N.Int64())
		case v.N.IsInt64():
			l.emit(instr.I64_CONST, uint64(v.N.Int64()))
		default:
			l.constGet(vmtypes.String(v.N.String()))
			l.hostCall("spry.int", "parse", sigStrInt)
		}
	case ast.Float:
		l.emit(instr.F64_CONST, math.Float64bits(float64(v)))
	case ast.Bool:
		l.pushBool(bool(v))
	case ast.Str:
		l.constGet(vmtypes.String(v))
	case ast.None:
		l.emit(instr.REF_NULL)
	default:
		gen("%s: constant of type %s is not supported yet", qualified(l.f), c.Typ)
	}
}

// pushBool pushes an i1: a comparison produces the kind that i1 slots and
// host functions expect, which I32_CONST does not.
func (l *lowerer) pushBool(b bool) {
	n := uint64(0)
	if !b {
		n = 1
	}
	l.emit(instr.I32_CONST, n)
	l.emit(instr.I32_EQZ)
}

// callFunc pushes the placeholder or function constant and calls it.
func (l *lowerer) callConst(fn *vmtypes.Function) {
	l.constGet(fn)
	l.emit(instr.CALL)
}

func (l *lowerer) constGet(v vmtypes.Value) {
	idx := l.u.pb.Const(v)
	if idx < 0 || idx > maxConst {
		gen("%s: constant pool overflow", qualified(l.f))
	}
	l.emit(instr.CONST_GET, uint64(idx))
}

func gen(format string, args ...any) {
	panic(genError{fmt.Errorf("%w: %s", ErrGen, fmt.Sprintf(format, args...))})
}

func (l *lowerer) emit(op instr.Opcode, operands ...uint64) {
	l.fb.Emit(op, operands...)
	l.srcs = append(l.srcs, l.cur)
}
