package builtins

import (
	"math/big"

	"github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/types"
)

// Bigint is the heap value of an int beyond int64 (ADR 0004). Bigints are
// hash-consed per Runtime: while one is alive, every equal value is that
// object, so identity is value equality when a bigint is a map key.
//
// The value is immutable; callers MUST NOT change what Int returns.
type Bigint struct {
	val   *big.Int
	key   string
	addr  int
	table map[string]*Bigint
}

type bigintType struct{}

var (
	_ types.Value = (*Bigint)(nil)
	_ types.Type  = bigintType{}
)

var typeBigint types.Type = bigintType{}

// Int reads the int word w, which is borrowed. The result is a fresh value.
func Int(vm *interp.Interpreter, w types.Boxed) (*big.Int, error) {
	switch w.Kind() {
	case types.KindI64:
		return big.NewInt(w.I64()), nil
	case types.KindRef:
		v, err := vm.Load(w.Ref())
		if err != nil {
			return nil, err
		}
		switch v := v.(type) {
		case types.I64:
			return big.NewInt(int64(v)), nil
		case *Bigint:
			return new(big.Int).Set(v.val), nil
		}
	}
	return nil, ErrOperand
}

// Value returns the value of b, which the caller MUST NOT modify.
func (b *Bigint) Value() *big.Int {
	return b.val
}

// Close removes b from the hash-cons table when the VM frees it.
func (b *Bigint) Close() error {
	if b.table[b.key] == b {
		delete(b.table, b.key)
	}
	return nil
}

func (b *Bigint) Kind() types.Kind {
	return types.KindRef
}

func (b *Bigint) Type() types.Type {
	return typeBigint
}

func (bigintType) Kind() types.Kind {
	return types.KindRef
}

func (bigintType) Cast(other types.Type) bool {
	return other == typeBigint
}

func (bigintType) Equals(other types.Type) bool {
	return other == typeBigint
}

func (b *Bigint) String() string {
	return b.val.String()
}

func (bigintType) String() string {
	return "bigint"
}

func wordOf(vm *interp.Interpreter, v int64) (types.Boxed, error) {
	if types.IsBoxable(v) {
		return types.BoxI64(v), nil
	}
	addr, err := vm.Alloc(types.I64(v))
	if err != nil {
		return 0, err
	}
	return types.BoxRef(addr), nil
}

func intKey(x *big.Int) string {
	return string(append([]byte{byte(x.Sign() + 1)}, x.Bytes()...))
}
