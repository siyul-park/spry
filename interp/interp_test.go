package interp_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/siyul-park/minivm/instr"
	vminterp "github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/program"
	"github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/builtins"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/token"
)

func TestNew(t *testing.T) {
	anyT := types.TypeAny()
	add := stub("spry.int.add", []types.Type{anyT, anyT}, anyT)
	code := program.New(nil, program.WithConstants(add))

	tests := []struct {
		name   string
		module string
		fn     string
		sig    builtins.Signature
		err    string
	}{
		{"builtin of the declared signature", "spry.int", "add", sigIntInt, ""},
		{"missing name", "spry.int", "plus", sigIntInt, "spry.int.plus"},
		{"missing module", "other", "add", sigIntInt, "other.add"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := interp.NewProgram(code, nil, nil, nil, []interp.Import{{Const: 0, Module: tt.module, Name: tt.fn, Type: tt.sig}}, nil)
			require.NoError(t, err)

			vm, err := interp.New(p)

			if tt.err == "" {
				require.NoError(t, err)
				require.NoError(t, vm.Close())
				return
			}
			require.ErrorIs(t, err, interp.ErrLink)
			require.ErrorContains(t, err, tt.err)
		})
	}

	t.Run("provider with another signature", func(t *testing.T) {
		cmp := stub("spry.int.eq", []types.Type{anyT, anyT}, anyT)
		p, err := interp.NewProgram(program.New(nil, program.WithConstants(cmp)), nil, nil, nil,
			[]interp.Import{{Const: 0, Module: "spry.int", Name: "eq", Type: sigIntInt}}, nil)
		require.NoError(t, err)

		_, err = interp.New(p)

		require.ErrorIs(t, err, interp.ErrLink)
		require.ErrorContains(t, err, "spry.int.eq")
	})

	t.Run("nil program", func(t *testing.T) {
		_, err := interp.New(nil)

		require.ErrorIs(t, err, interp.ErrProgram)
	})

	t.Run("program is not modified by linking", func(t *testing.T) {
		p, err := interp.NewProgram(code, nil, nil, nil, []interp.Import{{Const: 0, Module: "spry.int", Name: "add", Type: sigIntInt}}, nil)
		require.NoError(t, err)

		vm, err := interp.New(p)
		require.NoError(t, err)
		require.NoError(t, vm.Close())

		require.Same(t, add, code.Constants[0])
	})
}

func TestInterpreter_Run(t *testing.T) {
	anyT, strT := types.TypeAny(), types.TypeString()
	file := func(line int) token.Position { return token.Position{Filename: "m.py", Line: line, Column: 5} }
	end := func(line int) token.Position { return token.Position{Filename: "m.py", Line: line, Column: 12} }
	main := interp.Func{Const: -1, QualName: "<module>", Module: "__main__", File: "m.py"}
	text := "x = f()\n    return 1 // 0\n"
	read := interp.WithSource(func(name string) ([]byte, bool) { return []byte(text), name == "m.py" })

	t.Run("prints through linked builtins", func(t *testing.T) {
		pow, toStr, print := stub("spry.int.pow", []types.Type{anyT, anyT}, anyT), stub("spry.int.str", []types.Type{anyT}, strT), stub("spry.str.print", []types.Type{strT})
		top := []instr.Instruction{
			instr.MustNew(instr.I64_CONST, 2), instr.MustNew(instr.I64_CONST, 70), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.CONST_GET, 2), instr.MustNew(instr.CALL),
		}
		p, err := interp.NewProgram(program.New(top, program.WithConstants(pow, toStr, print)), []interp.Func{main}, nil, nil, []interp.Import{
			{Const: 0, Module: "spry.int", Name: "pow", Type: sigIntInt},
			{Const: 1, Module: "spry.int", Name: "str", Type: builtins.Signature{Params: []string{"int"}, Result: "str"}},
			{Const: 2, Module: "spry.str", Name: "print", Type: sigStr},
		}, nil)
		require.NoError(t, err)
		var out bytes.Buffer
		vm, err := interp.New(p, interp.WithStdout(&out))
		require.NoError(t, err)
		defer vm.Close()

		err = vm.Run(context.Background())

		require.NoError(t, err)
		require.Equal(t, "1180591620717411303424\n", out.String())
	})

	t.Run("host raise is an exception with its traceback", func(t *testing.T) {
		div := stub("spry.int.floordiv", []types.Type{anyT, anyT}, anyT)
		body := []instr.Instruction{
			instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL),
			instr.MustNew(instr.RETURN),
		}
		f := &types.Function{
			Typ: &types.FunctionType{Returns: []types.Type{anyT}}, Code: instr.Marshal(body), Name: "m.f",
			Positions: []instr.Position{{IP: 0, Source: 1}},
		}
		top := []instr.Instruction{instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL)}
		code := program.New(top, program.WithConstants(div, f), program.WithPositions(instr.Position{IP: 0, Source: 2}))
		p, err := interp.NewProgram(code,
			[]interp.Func{main, {Const: 1, QualName: "f", Module: "__main__", File: "m.py", Line: 1}},
			[]interp.Source{{Func: 1, Pos: file(2), End: end(2)}, {Func: 0, Pos: file(1), End: end(1)}},
			nil, []interp.Import{{Const: 0, Module: "spry.int", Name: "floordiv", Type: sigIntInt}}, nil)
		require.NoError(t, err)
		vm, err := interp.New(p, read)
		require.NoError(t, err)
		defer vm.Close()

		err = vm.Run(context.Background())

		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Equal(t, &interp.Exception{
			Class:   "ZeroDivisionError",
			Message: "division by zero",
			Traceback: []interp.Frame{
				{File: "m.py", Name: "<module>", Pos: file(1), End: end(1), Line: "x = f()"},
				{File: "m.py", Name: "f", Pos: file(2), End: end(2), Line: "    return 1 // 0"},
			},
		}, exc)
	})

	t.Run("source lines are read from disk by default", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "m.py")
		require.NoError(t, os.WriteFile(path, []byte("print(1 // 0)\n"), 0o600))
		div := stub("spry.int.floordiv", []types.Type{anyT, anyT}, anyT)
		top := []instr.Instruction{instr.MustNew(instr.I64_CONST, 1), instr.MustNew(instr.I64_CONST, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}
		code := program.New(top, program.WithConstants(div), program.WithPositions(instr.Position{IP: 0, Source: 1}))
		p, err := interp.NewProgram(code, []interp.Func{{Const: -1, QualName: "<module>", File: path}},
			[]interp.Source{{Func: 0, Pos: token.Position{Line: 1, Column: 7}, End: token.Position{Line: 1, Column: 13}}}, nil,
			[]interp.Import{{Const: 0, Module: "spry.int", Name: "floordiv", Type: sigIntInt}}, nil)
		require.NoError(t, err)
		vm, err := interp.New(p)
		require.NoError(t, err)
		defer vm.Close()

		err = vm.Run(context.Background())

		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Len(t, exc.Traceback, 1)
		require.Equal(t, "print(1 // 0)", exc.Traceback[0].Line)
	})

	t.Run("trap is the exception of its source", func(t *testing.T) {
		tests := []struct {
			name string
			trap interp.Trap
			want string
		}{
			{"list index", interp.TrapListIndex, "IndexError: list index out of range"},
			{"tuple index", interp.TrapTupleIndex, "IndexError: tuple index out of range"},
			{"no trap kind", interp.TrapNone, "RuntimeError: index out of range"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				top := []instr.Instruction{
					instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0),
					instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.ARRAY_GET),
				}
				code := program.New(top, program.WithTypes(types.TypeI32Array()), program.WithPositions(instr.Position{IP: 0, Source: 1}))
				p, err := interp.NewProgram(code, []interp.Func{main}, []interp.Source{{Func: 0, Pos: file(1), End: end(1), Trap: tt.trap}}, nil, nil, nil)
				require.NoError(t, err)
				vm, err := interp.New(p)
				require.NoError(t, err)
				defer vm.Close()

				err = vm.Run(context.Background())

				var exc *interp.Exception
				require.ErrorAs(t, err, &exc)
				require.Equal(t, tt.want, exc.Error())
				require.Len(t, exc.Traceback, 1)
			})
		}
	})

	t.Run("thrown instance", func(t *testing.T) {
		// BaseException's prefix: class ID, args, __cause__, __context__, __suppress_context__.
		inst := types.NewStructType(
			types.NewStructField(types.TypeI32()), types.NewStructField(anyT, types.FieldWithName("args")),
			types.NewStructField(anyT, types.FieldWithName("__cause__")), types.NewStructField(anyT, types.FieldWithName("__context__")),
			types.NewStructField(types.TypeI1(), types.FieldWithName("__suppress_context__")),
		)
		fields := []builtins.Field{{Name: "args", Type: "tuple<any...>"}, {Name: "__cause__", Type: "any"}, {Name: "__context__", Type: "any"}, {Name: "__suppress_context__", Type: "i1"}}
		classes := []builtins.Class{
			{Name: "Exception", Module: "builtins", ID: 0, Fields: fields},
			{Name: "ValueError", Module: "builtins", ID: 1, Bases: []int{0}, Fields: fields},
			{Name: "AppError", Module: "app", ID: 2, Bases: []int{0}, Fields: fields},
			{Name: "KeyError", Module: "builtins", ID: 3, Bases: []int{0}, Fields: fields},
		}
		// build makes an instance of class id with the constants in args and an optional chained instance in field.
		build := func(id uint64, args []int, chain []instr.Instruction, field int, suppress bool) []instr.Instruction {
			out := []instr.Instruction{instr.MustNew(instr.I32_CONST, id)}
			for _, a := range args {
				out = append(out, instr.MustNew(instr.CONST_GET, uint64(a)))
			}
			out = append(out, instr.MustNew(instr.I32_CONST, uint64(len(args))), instr.MustNew(instr.ARRAY_NEW, 1))
			for slot := 2; slot <= 3; slot++ {
				if slot == field {
					out = append(out, chain...)
				} else {
					out = append(out, instr.MustNew(instr.REF_NULL))
				}
			}
			flag := uint64(1)
			if suppress {
				flag = 0
			}
			return append(out, instr.MustNew(instr.I32_CONST, flag), instr.MustNew(instr.I32_EQZ), instr.MustNew(instr.STRUCT_NEW, 0))
		}
		throw := func(id uint64) []instr.Instruction {
			return []instr.Instruction{instr.MustNew(instr.I32_CONST, uint64(types.ErrorCodeUserBase)+id), instr.MustNew(instr.ERROR_NEW), instr.MustNew(instr.THROW)}
		}

		tests := []struct {
			name string
			top  []instr.Instruction
			want interp.Exception
		}{
			{
				name: "class and the only argument",
				top:  append(build(1, []int{0}, nil, 0, false), throw(1)...),
				want: interp.Exception{Class: "ValueError", Message: "bad"},
			},
			{
				name: "no argument is an empty message",
				top:  append(build(1, nil, nil, 0, false), throw(1)...),
				want: interp.Exception{Class: "ValueError"},
			},
			{
				name: "several arguments are the tuple",
				top:  append(build(1, []int{0, 1}, nil, 0, false), throw(1)...),
				want: interp.Exception{Class: "ValueError", Message: "('bad', 'inner')"},
			},
			{
				name: "KeyError shows the repr of its key",
				top:  append(build(3, []int{0}, nil, 0, false), throw(3)...),
				want: interp.Exception{Class: "KeyError", Message: "'bad'"},
			},
			{
				name: "class of another module is qualified",
				top:  append(build(2, []int{0}, nil, 0, false), throw(2)...),
				want: interp.Exception{Class: "app.AppError", Message: "bad"},
			},
			{
				name: "explicit cause",
				top:  append(build(1, []int{0}, build(0, []int{1}, nil, 0, false), 2, true), throw(1)...),
				want: interp.Exception{Class: "ValueError", Message: "bad", Direct: true, Cause: &interp.Exception{Class: "Exception", Message: "inner"}},
			},
			{
				name: "implicit context",
				top:  append(build(1, []int{0}, build(0, []int{1}, nil, 0, false), 3, false), throw(1)...),
				want: interp.Exception{Class: "ValueError", Message: "bad", Cause: &interp.Exception{Class: "Exception", Message: "inner"}},
			},
			{
				name: "a suppressed context is not chained",
				top:  append(build(1, []int{0}, build(0, []int{1}, nil, 0, false), 3, true), throw(1)...),
				want: interp.Exception{Class: "ValueError", Message: "bad"},
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				code := program.New(tt.top, program.WithConstants(types.String("bad"), types.String("inner")), program.WithTypes(inst, types.NewArrayType(anyT)),
					program.WithPositions(instr.Position{IP: 0, Source: 1}))
				p, err := interp.NewProgram(code, []interp.Func{main}, []interp.Source{{Func: 0, Pos: file(1), End: end(1)}}, classes, nil, nil)
				require.NoError(t, err)
				vm, err := interp.New(p)
				require.NoError(t, err)
				defer vm.Close()

				err = vm.Run(context.Background())

				var exc *interp.Exception
				require.ErrorAs(t, err, &exc)
				want := tt.want
				want.Traceback = []interp.Frame{{File: "m.py", Name: "<module>", Pos: file(1), End: end(1)}}
				require.Equal(t, &want, exc)
			})
		}
	})

	t.Run("host function raises an instance", func(t *testing.T) {
		inst := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(anyT, types.FieldWithName("args")))
		classes := []builtins.Class{{Name: "ValueError", Module: "builtins", ID: 0, Fields: []builtins.Field{{Name: "args", Type: "tuple<any...>"}}}}
		raise := vminterp.NewHostFunction(&types.FunctionType{Params: []types.Type{anyT}},
			func(vm *vminterp.Interpreter, params []types.Boxed) ([]types.Boxed, error) {
				exc, err := builtins.NewException(vm, params[0])
				if err != nil {
					return nil, err
				}
				return nil, exc
			})
		top := []instr.Instruction{
			instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.I32_CONST, 1), instr.MustNew(instr.ARRAY_NEW, 1),
			instr.MustNew(instr.STRUCT_NEW, 0), instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
		}
		code := program.New(top, program.WithConstants(types.String("bad"), raise), program.WithTypes(inst, types.NewArrayType(anyT)))
		p, err := interp.NewProgram(code, []interp.Func{main}, nil, classes, nil, nil)
		require.NoError(t, err)
		vm, err := interp.New(p)
		require.NoError(t, err)
		defer vm.Close()

		err = vm.Run(context.Background())

		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Equal(t, "ValueError: bad", exc.Error())
	})

	t.Run("SystemExit is an exit with its reduced code", func(t *testing.T) {
		inst := types.NewStructType(types.NewStructField(types.TypeI32()), types.NewStructField(anyT, types.FieldWithName("code")))
		classes := []builtins.Class{
			{Name: "BaseException", ID: 0},
			{Name: "SystemExit", ID: 1, Bases: []int{0}, Fields: []builtins.Field{{Name: "code", Type: "any"}}},
			{Name: "Quit", Module: "app", ID: 2, Bases: []int{1}, Fields: []builtins.Field{{Name: "code", Type: "any"}}},
		}
		tests := []struct {
			name   string
			class  uint64
			code   instr.Instruction
			want   int
			stderr string
		}{
			{"None", 1, instr.MustNew(instr.REF_NULL), 0, ""},
			{"int", 1, instr.MustNew(instr.I64_CONST, 3), 3, ""},
			{"str is printed", 1, instr.MustNew(instr.CONST_GET, 0), 1, "bye\n"},
			{"subclass", 2, instr.MustNew(instr.I64_CONST, 7), 7, ""},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				top := []instr.Instruction{
					instr.MustNew(instr.I32_CONST, tt.class), tt.code, instr.MustNew(instr.STRUCT_NEW, 0),
					instr.MustNew(instr.I32_CONST, uint64(types.ErrorCodeUserBase)+tt.class), instr.MustNew(instr.ERROR_NEW), instr.MustNew(instr.THROW),
				}
				code := program.New(top, program.WithConstants(types.String("bye")), program.WithTypes(inst))
				p, err := interp.NewProgram(code, []interp.Func{main}, nil, classes, nil, nil)
				require.NoError(t, err)
				var stderr bytes.Buffer
				vm, err := interp.New(p, interp.WithStderr(&stderr))
				require.NoError(t, err)
				defer vm.Close()

				err = vm.Run(context.Background())

				var exit *interp.Exit
				require.ErrorAs(t, err, &exit)
				require.Equal(t, tt.want, exit.Code)
				require.Equal(t, tt.stderr, stderr.String())
			})
		}
	})

	t.Run("the landing host function makes the instance of a host failure or a trap", func(t *testing.T) {
		fields := []builtins.Field{
			{Name: "args", Type: "tuple<any...>"}, {Name: "__cause__", Type: "@BaseException?"}, {Name: "__context__", Type: "@BaseException?"},
			{Name: "__suppress_context__", Type: "i1"}, {Name: "__traceback__", Type: "any"},
		}
		classes := []builtins.Class{
			{Name: "BaseException", Module: "builtins", ID: 0, Fields: fields},
			{Name: "ValueError", Module: "builtins", ID: 1, Bases: []int{0}, Fields: fields},
			{Name: "KeyError", Module: "builtins", ID: 2, Bases: []int{0}, Fields: fields},
			{Name: "IndexError", Module: "builtins", ID: 3, Bases: []int{0}, Fields: fields},
		}
		failing := func(err error) *vminterp.HostFunction {
			return vminterp.NewHostFunction(&types.FunctionType{}, func(*vminterp.Interpreter, []types.Boxed) ([]types.Boxed, error) { return nil, err })
		}
		make := stub("spry.exc.make", []types.Type{anyT}, anyT)
		// The protected call is the first two instructions; the handler turns the
		// Error it receives into an instance and throws that.
		catch := []instr.Instruction{
			instr.MustNew(instr.CONST_GET, 1), instr.MustNew(instr.CALL),
			instr.MustNew(instr.I32_CONST, uint64(types.ErrorCodeUserBase)), instr.MustNew(instr.ERROR_NEW), instr.MustNew(instr.THROW),
		}
		tests := []struct {
			name string
			call []instr.Instruction
			fn   *vminterp.HostFunction
			want string
		}{
			{"Raise names the class and the message", []instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}, failing(&builtins.Raise{Class: "ValueError", Message: "bad"}), "ValueError: bad"},
			{"a KeyError keeps its key as the only argument", []instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)},
				failing(&builtins.RaiseArgs{Raise: &builtins.Raise{Class: "KeyError", Message: "'k'"}, Args: []any{"k"}}), "KeyError: 'k'"},
			{"a trap is the class of its source", []instr.Instruction{instr.MustNew(instr.I32_CONST, 0), instr.MustNew(instr.ARRAY_NEW_DEFAULT, 0), instr.MustNew(instr.I32_CONST, 5), instr.MustNew(instr.ARRAY_GET)}, nil, "IndexError: list index out of range"},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				consts := []types.Value{stub("host", nil), make}
				if tt.fn != nil {
					consts[0] = tt.fn
				}
				ret := instr.MustNew(instr.RETURN)
				top := append(append(append([]instr.Instruction(nil), tt.call...), ret), catch...)
				// Handler: the call, which ends where the catch starts.
				stop := len(instr.Marshal(tt.call))
				landing := len(instr.Marshal(append(append([]instr.Instruction(nil), tt.call...), ret)))
				code := program.New(top, program.WithConstants(consts...), program.WithTypes(types.TypeI32Array()),
					program.WithHandlers(instr.Handler{Start: 0, End: stop, Catch: landing, Depth: 0}),
					program.WithPositions(instr.Position{IP: 0, Source: 1}))
				p, err := interp.NewProgram(code, []interp.Func{main}, []interp.Source{{Func: 0, Pos: file(1), End: end(1), Trap: interp.TrapListIndex}}, classes, []interp.Import{{Const: 1, Module: "spry.exc", Name: "make", Type: builtins.Signature{Params: []string{"any"}, Result: "any"}}}, nil)
				require.NoError(t, err)
				vm, err := interp.New(p)
				require.NoError(t, err)
				defer vm.Close()

				err = vm.Run(context.Background())

				var exc *interp.Exception
				require.ErrorAs(t, err, &exc)
				require.Equal(t, tt.want, exc.Error())
			})
		}
	})

	t.Run("deep recursion is RecursionError", func(t *testing.T) {
		f := &types.Function{
			Typ:  &types.FunctionType{},
			Code: instr.Marshal([]instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL), instr.MustNew(instr.RETURN)}),
			Name: "m.f", Positions: []instr.Position{{IP: 0, Source: 1}},
		}
		top := []instr.Instruction{instr.MustNew(instr.CONST_GET, 0), instr.MustNew(instr.CALL)}
		p, err := interp.NewProgram(program.New(top, program.WithConstants(f)),
			[]interp.Func{main, {Const: 0, QualName: "f", File: "m.py"}}, []interp.Source{{Func: 1, Pos: file(2), End: end(2)}}, nil, nil, nil)
		require.NoError(t, err)
		vm, err := interp.New(p)
		require.NoError(t, err)
		defer vm.Close()

		err = vm.Run(context.Background())

		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Equal(t, "RecursionError: maximum recursion depth exceeded", exc.Error())
		require.Len(t, exc.Traceback, interp.RecursionLimit)
	})

	t.Run("unknown failure is RuntimeError", func(t *testing.T) {
		p, err := interp.NewProgram(program.New([]instr.Instruction{instr.MustNew(instr.UNREACHABLE)}), []interp.Func{main}, nil, nil, nil, nil)
		require.NoError(t, err)
		vm, err := interp.New(p)
		require.NoError(t, err)
		defer vm.Close()

		err = vm.Run(context.Background())

		var exc *interp.Exception
		require.ErrorAs(t, err, &exc)
		require.Equal(t, "RuntimeError: unreachable executed", exc.Error())
	})

	t.Run("limits keep their sentinel", func(t *testing.T) {
		spin := func() *program.Program {
			b := program.NewBuilder()
			l := b.Label()
			return b.Bind(l).Br(l).MustBuild()
		}
		tests := []struct {
			name string
			opts []interp.Option
			ctx  func() (context.Context, context.CancelFunc)
			want error
		}{
			{"fuel", []interp.Option{interp.WithFuel(1000)}, func() (context.Context, context.CancelFunc) { return context.WithCancel(context.Background()) }, vminterp.ErrFuelExhausted},
			{"deadline", nil, func() (context.Context, context.CancelFunc) {
				return context.WithTimeout(context.Background(), 20*time.Millisecond)
			}, context.DeadlineExceeded},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				p, err := interp.NewProgram(spin(), []interp.Func{main}, nil, nil, nil, nil)
				require.NoError(t, err)
				vm, err := interp.New(p, tt.opts...)
				require.NoError(t, err)
				defer vm.Close()
				ctx, cancel := tt.ctx()
				defer cancel()

				err = vm.Run(ctx)

				require.ErrorIs(t, err, tt.want)
				var exc *interp.Exception
				require.False(t, errors.As(err, &exc))
			})
		}
	})
}

func TestInterpreter_Close(t *testing.T) {
	p, err := interp.NewProgram(program.New(nil), nil, nil, nil, nil, nil)
	require.NoError(t, err)
	vm, err := interp.New(p)
	require.NoError(t, err)

	require.NoError(t, vm.Close())
	require.NoError(t, vm.Close())
}

func TestOptions(t *testing.T) {
	p, err := interp.NewProgram(program.New(nil), nil, nil, nil, nil, nil)
	require.NoError(t, err)

	tests := []struct {
		name string
		opt  interp.Option
	}{
		{"WithStdin", interp.WithStdin(strings.NewReader("input"))},
		{"WithArgs", interp.WithArgs([]string{"prog", "arg"})},
		{"WithEnv", interp.WithEnv([]string{"KEY=value"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			vm, err := interp.New(p, tt.opt)
			require.NoError(t, err)
			defer vm.Close()

			require.NoError(t, vm.Run(context.Background()))
		})
	}
}
