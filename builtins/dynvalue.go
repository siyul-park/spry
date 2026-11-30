package builtins

import (
	"math"
	"math/big"
	"strconv"
	"unicode/utf8"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// The builtins that a program passes as values (key=len, map(str, xs)): each
// takes one any operand, whatever its type, and returns an any. A call with
// the type known at compile time never comes here; it is lowered by type.

var sigDynValue = Signature{[]string{"any"}, "any"}

func (r *Runtime) registerDynValues() {
	r.unaryValues = map[string]hostFunc{
		"__len__": r.valueLen, "__abs__": r.valueAbs, "__str__": r.valueStr, "__repr__": r.valueRepr,
		"__int__": r.valueInt, "__float__": r.valueFloat,
	}
	for name, fn := range map[string]hostFunc{
		"len": r.valueLen, "abs": r.valueAbs, "str": r.valueStr, "repr": r.valueRepr, "int": r.valueInt,
		"float": r.valueFloat, "bool": r.valueBool, "ord": r.valueOrd, "chr": r.valueChr,
	} {
		r.register(modDyn, name, sigDynValue, fn)
	}
}

func (r *Runtime) valueLen(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	k, v := classify(vm, p[0])
	var n int
	switch k {
	case dStr:
		n = utf8.RuneCountInString(string(v.(types.String)))
	case dBytes, dList, dTuple:
		_, ws, err := seqOf(vm, p[0])
		if err != nil {
			return nil, err
		}
		n = ws.n
	case dDict:
		n = v.(*types.Map).Len()
	default:
		return nil, &Raise{"TypeError", "object of type '" + kindNames[k] + "' has no len()"}
	}
	return []types.Boxed{types.BoxI64(int64(n))}, nil
}

func (r *Runtime) valueAbs(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	k, _ := classify(vm, p[0])
	switch k {
	case dFloat:
		return []types.Boxed{types.BoxF64(math.Abs(p[0].F64()))}, nil
	case dBool, dInt:
		x, err := intOfWord(vm, p[0])
		if err != nil {
			return nil, err
		}
		return r.intResult(vm, new(big.Int).Abs(x))
	}
	return nil, &Raise{"TypeError", "bad operand type for abs(): '" + kindNames[k] + "'"}
}

func (r *Runtime) valueStr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := r.strDynamic(vm, p[0])
	if err != nil {
		return nil, err
	}
	return strResult(vm, s)
}

func (r *Runtime) valueRepr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	s, err := r.reprDynamic(vm, p[0])
	if err != nil {
		return nil, err
	}
	return strResult(vm, s)
}

func (r *Runtime) valueInt(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	k, v := classify(vm, p[0])
	switch k {
	case dBool, dInt:
		x, err := intOfWord(vm, p[0])
		if err != nil {
			return nil, err
		}
		return r.intResult(vm, x)
	case dFloat:
		return r.floatToInt(vm, p)
	case dStr:
		x, ok := parseInt(string(v.(types.String)))
		if !ok {
			return nil, &Raise{"ValueError", "invalid literal for int() with base 10: " + reprStr(string(v.(types.String)))}
		}
		return r.intResult(vm, x)
	}
	return nil, &Raise{"TypeError", "int() argument must be a string, a bytes-like object or a real number, not '" + kindNames[k] + "'"}
}

func (r *Runtime) valueFloat(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	k, v := classify(vm, p[0])
	switch k {
	case dFloat:
		return []types.Boxed{p[0]}, nil
	case dBool, dInt:
		f, err := asFloat(vm, p[0], k)
		return []types.Boxed{types.BoxF64(f)}, err
	case dStr:
		f, ok := parseFloat(string(v.(types.String)))
		if !ok {
			return nil, &Raise{"ValueError", "could not convert string to float: " + reprStr(string(v.(types.String)))}
		}
		return []types.Boxed{types.BoxF64(f)}, nil
	}
	return nil, &Raise{"TypeError", "float() argument must be a string or a real number, not '" + kindNames[k] + "'"}
}

func (r *Runtime) valueBool(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	k, _ := classify(vm, p[0])
	t, err := r.truth(vm, p[0], k)
	return []types.Boxed{types.BoxI1(t)}, err
}

func (r *Runtime) valueOrd(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	k, v := classify(vm, p[0])
	if k != dStr {
		return nil, &Raise{"TypeError", "ord() expected string of length 1, but " + kindNames[k] + " found"}
	}
	s := string(v.(types.String))
	if utf8.RuneCountInString(s) != 1 {
		return nil, &Raise{"TypeError", "ord() expected a character, but string of length " + strconv.Itoa(utf8.RuneCountInString(s)) + " found"}
	}
	c, _ := utf8.DecodeRuneInString(s)
	return []types.Boxed{types.BoxI64(int64(c))}, nil
}

func (r *Runtime) valueChr(vm *interp.Interpreter, p []types.Boxed) ([]types.Boxed, error) {
	k, _ := classify(vm, p[0])
	if k != dInt && k != dBool {
		return nil, &Raise{"TypeError", "'" + kindNames[k] + "' object cannot be interpreted as an integer"}
	}
	x, err := intOfWord(vm, p[0])
	if err != nil {
		return nil, err
	}
	if !x.IsInt64() || x.Int64() < 0 || x.Int64() > 0x10ffff {
		return nil, &Raise{"ValueError", "chr() arg not in range(0x110000)"}
	}
	return strResult(vm, string(rune(x.Int64())))
}
