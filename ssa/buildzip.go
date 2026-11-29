package ssa

import (
	"github.com/siyul-park/spry/ast"
	"github.com/siyul-park/spry/types"
)

// fusedFor lowers a for statement over enumerate(...) or zip(...), and
// reports whether the iterable is one.
func (f *fbuild) fusedFor(st *ast.For) bool {
	name, args, ok := f.fusedCall(st.Iter)
	if !ok {
		return false
	}
	exit := f.newBlock()
	done := f.fusedLoop(st.Iter, name, args, func(items []Value, pair Type, cont *Block) {
		f.assignItems(st.Target, items, pair)
		f.loops = append(f.loops, &loopCtx{brk: exit, cont: cont, depth: len(f.regions)})
		f.stmts(st.Body)
		f.loops = f.loops[:len(f.loops)-1]
	})
	f.start(done)
	f.stmts(st.OrElse)
	f.jump(exit)
	f.merge(exit)
	return true
}

// fusedCall returns the arguments of iter if it calls the builtin enumerate
// (one iterable and an optional int start) or zip (two or three iterables),
// whose iterables are not instances of classes of the program: the loops that
// consume it then read the iterables themselves instead of a value that
// no instruction represents.
func (f *fbuild) fusedCall(iter ast.Expr) (name string, args []ast.Expr, ok bool) {
	e, isCall := iter.(*ast.Call)
	if !isCall {
		return "", nil, false
	}
	n, isName := e.Func.(*ast.Name)
	if !isName || (n.ID != "enumerate" && n.ID != "zip") || f.b.info.Defined[n] == types.Undefined || f.b.info.Defined[n] == types.MaybeDefined {
		return "", nil, false
	}
	c := f.spec.Calls[e]
	if c == nil || c.Target != nil || c.Func == nil || c.Func.Module().Name() != "builtins" {
		return "", nil, false
	}
	if t := f.irType(e); t.Kind != KindIter || len(t.Elems) != 1 || t.Elems[0].Kind != KindTuple {
		return "", nil, false
	}
	for _, a := range e.Args {
		if _, star := a.(*ast.Starred); star {
			return "", nil, false
		}
	}
	switch n.ID {
	case "enumerate":
		if len(e.Args) < 1 || len(e.Args)+len(e.Keywords) > 2 {
			return "", nil, false
		}
		args = append(args, e.Args...)
		for _, k := range e.Keywords {
			if k.Arg == nil || *k.Arg != "start" || len(args) != 1 {
				return "", nil, false
			}
			args = append(args, k.Value)
		}
	default:
		if len(e.Keywords) > 0 || len(e.Args) < 2 || len(e.Args) > 3 {
			return "", nil, false
		}
		args = e.Args
	}
	if t := f.irType(args[0]); t.Kind == KindClass || t.Nullable {
		return "", nil, false
	}
	if n.ID == "zip" {
		for _, a := range args {
			if t := f.irType(a); t.Kind == KindClass || t.Nullable {
				return "", nil, false
			}
		}
	}
	return n.ID, args, true
}

// fusedLoop lowers a loop over enumerate(...) or zip(...), which the caller
// recognized with fusedCall. The iterables are evaluated once, in order. The
// body builds the statements of one iteration from the tuple of the items and
// ends at cont, where the iteration goes on; it gets the items of the tuple the
// iteration gives, which a target that unpacks it takes without a tuple. The returned block is where the
// loop ends when an iterable is exhausted.
func (f *fbuild) fusedLoop(iter ast.Expr, name string, args []ast.Expr, body func(items []Value, pair Type, cont *Block)) *Block {
	pair := f.irType(iter).Elems[0]
	var its []Value
	for i, a := range args {
		if name == "enumerate" && i == 1 {
			break
		}
		item := pair.Elems[i]
		if name == "enumerate" {
			item = pair.Elems[1]
		}
		its = append(its, f.iterOf(f.expr(a), item))
	}
	var counter *Block
	if name == "enumerate" {
		start := Value(intConst(0))
		if len(args) == 2 {
			start = f.conv(f.expr(args[1]), tyInt)
		}
		counter = f.newBlock(tyInt)
		f.jump(counter, start)
		f.start(counter)
	} else {
		counter = f.newBlock()
		f.jump(counter)
		f.start(counter)
	}
	done := f.newBlock()
	for _, it := range its {
		next := f.newBlock()
		f.branch(f.advance(it), next, done)
		f.seal(next)
		f.start(next)
	}
	f.seal(done)
	items := make([]Value, 0, len(pair.Elems))
	if name == "enumerate" {
		items = append(items, counter.Params[0])
	}
	for i, it := range its {
		elem := pair.Elems[i]
		if name == "enumerate" {
			elem = pair.Elems[1]
		}
		items = append(items, f.val(OpCurrent, itemType(TypeOf(it), elem), it))
	}
	cont := f.newBlock()
	body(items, pair, cont)
	f.jump(cont)
	f.merge(cont)
	if f.alive() {
		if name == "enumerate" {
			f.jump(counter, f.val(OpAdd, tyInt, counter.Params[0], intConst(1)))
		} else {
			f.jump(counter)
		}
	}
	f.seal(counter)
	return done
}

// assignItems stores the items of an iteration in the target: a tuple of
// names takes them one by one, any other target takes the tuple.
func (f *fbuild) assignItems(target ast.Expr, items []Value, pair Type) {
	if tup, ok := target.(*ast.Tuple); ok && len(tup.Elts) == len(items) {
		plain := true
		for _, x := range tup.Elts {
			if _, star := x.(*ast.Starred); star {
				plain = false
			}
		}
		if plain {
			for i, x := range tup.Elts {
				f.assign(x, items[i], nil)
			}
			return
		}
	}
	f.assign(target, f.val(OpNewTuple, pair, items...), nil)
}
