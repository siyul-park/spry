package compiler_test

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/siyul-park/minivm/instr"
	vminterp "github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/prof"
	"github.com/siyul-park/minivm/program"
	vmtypes "github.com/siyul-park/minivm/types"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/compiler"
	"github.com/siyul-park/spry/interp"
)

// jitMode is how a benchmark configures the minivm tiers.
type jitMode struct {
	name string
	jit  int // interp.WithJIT: -1 threaded only, 1 compile at once
}

// intLoop is one kernel: its step, whether it is the mixed one and whether
// the loop is a range loop.
type intLoop struct {
	name, step string
	mix        bool
	ranged     bool
}

// intLoopN is the iteration count of one timed run; it amortizes the JIT
// compile of the loop (docs/benchmarks.md, In-process benchmarks).
const intLoopN = 2_000_000

// handJITScale lengthens the hand-assembled loop under the JIT, which runs so
// fast that the compile would otherwise dominate the timed run.
const handJITScale = 20

// intLoops are the kernels of the ADR 0004 fast-path benchmark. add is the
// sum loop; mix adds a multiply and a floor division. Both stay below 2^48,
// so every operation takes the int word fast path. The range kernels run the
// same loops as `for i in range(intLoopN)`, whose index intrange narrows to
// i32 (ADR 0015); only the accumulator stays an int word.
var intLoops = []intLoop{
	{"add", "s += i", false, false},
	{"mix", "s += i * 3 + i // 7", true, false},
	{"range-add", "s += i", false, true},
	{"range-mix", "s += i * 3 + i // 7", true, true},
}

var jitModes = []jitMode{{"threaded", -1}, {"jit", 1}}

func intLoopSource(k intLoop) string {
	step := k.step
	if k.ranged {
		return "def f() -> int:\n    s = 0\n    for i in range(" + strconv.Itoa(intLoopN) + "):\n        " + step + "\n    return s\n\nprint(f())\n"
	}
	return "def f(n: int) -> int:\n    s = 0\n    i = 0\n    while i < n:\n        " + step + "\n        i += 1\n    return s\n\nprint(f(" + strconv.Itoa(intLoopN) + "))\n"
}

// intLoopSum is the value the kernels print, computed in Go.
func intLoopSum(mix bool, n int) int64 {
	var s int64
	for i := int64(0); i < int64(n); i++ {
		if mix {
			s += i*3 + i/7
		} else {
			s += i
		}
	}
	return s
}

// handLoop assembles the loop with bare i64 locals and unchecked operations:
// what the narrowing of ADR 0015 produces, the lower bound for the int words.
func handLoop(mix bool, n int) *program.Program {
	b := vmtypes.NewFunctionBuilder(&vmtypes.FunctionType{Params: []vmtypes.Type{vmtypes.TypeI64()}, Returns: []vmtypes.Type{vmtypes.TypeI64()}}).
		Locals(vmtypes.TypeI64(), vmtypes.TypeI64())
	loop, done := b.Label(), b.Label()
	op := func(c instr.Opcode, operands ...uint64) instr.Instruction { return instr.MustNew(c, operands...) }
	b.Append(op(instr.I64_CONST, 0), op(instr.LOCAL_SET, 1), op(instr.I64_CONST, 0), op(instr.LOCAL_SET, 2))
	b.Bind(loop).Append(op(instr.LOCAL_GET, 2), op(instr.LOCAL_GET, 0), op(instr.I64_GE_S)).BrIf(done)
	if !mix {
		b.Append(op(instr.LOCAL_GET, 1), op(instr.LOCAL_GET, 2), op(instr.I64_ADD), op(instr.LOCAL_SET, 1))
	} else {
		b.Append(op(instr.LOCAL_GET, 1), op(instr.LOCAL_GET, 2), op(instr.I64_CONST, 3), op(instr.I64_MUL), op(instr.I64_ADD),
			op(instr.LOCAL_GET, 2), op(instr.I64_CONST, 7), op(instr.I64_DIV_S), op(instr.I64_ADD), op(instr.LOCAL_SET, 1))
	}
	b.Append(op(instr.LOCAL_GET, 2), op(instr.I64_CONST, 1), op(instr.I64_ADD), op(instr.LOCAL_SET, 2)).Br(loop)
	b.Bind(done).Append(op(instr.LOCAL_GET, 1), op(instr.RETURN))
	f := b.MustBuild()

	code := instr.NewBuilder()
	code.Emit(instr.I64_CONST, uint64(n)).Emit(instr.CONST_GET, 0).Emit(instr.CALL)
	assembled, err := code.Assemble()
	if err != nil {
		panic(err)
	}
	return program.New(assembled, program.WithConstants(f))
}

// nativeStats reads what the JIT did: loops and functions compiled, native
// entries, and the exits that left native code (bridges among them).
func nativeStats(p *prof.Profiler) (compiled, entries float64, exits map[string]float64) {
	exits = map[string]float64{}
	for _, m := range p.Metrics() {
		switch m.Name {
		case "vm_jit_compiles_total":
			if labelOf(m, "outcome") == "ok" {
				compiled += m.Value
			}
		case "vm_jit_entries_total":
			entries += m.Value
		case "vm_jit_exits_total":
			exits[labelOf(m, "kind")] += m.Value
		}
	}
	return compiled, entries, exits
}

func labelOf(m prof.Metric, key string) string {
	for _, l := range m.Labels {
		if l.Key == key {
			return l.Value
		}
	}
	return ""
}

// BenchmarkIntFastPath measures ns per loop iteration of the int word fast
// path (ADR 0004): the Python kernels compiled by spry at O0 and O2, against
// the hand-assembled bare i64 loop, each threaded and under the JIT.
func BenchmarkIntFastPath(b *testing.B) {
	for _, k := range intLoops {
		want := strconv.FormatInt(intLoopSum(k.mix, intLoopN), 10) + "\n"
		src := intLoopSource(k)
		for _, m := range jitModes {
			for _, level := range []int{0, 2} {
				b.Run(fmt.Sprintf("%s/spry-O%d/%s", k.name, level, m.name), func(b *testing.B) {
					skipUnlessJIT(b, m)
					p, err := compiler.Compile(optimized(b, "bench.py", src, level), compiler.WithLevel(level))
					require.NoError(b, err)
					require.Equal(b, want, runSpry(b, p, interp.WithJIT(m.jit)))
					benchSpry(b, p, m)
				})
			}
			b.Run(fmt.Sprintf("%s/i64/%s", k.name, m.name), func(b *testing.B) {
				skipUnlessJIT(b, m)
				n := intLoopN
				if m.jit >= 0 {
					n *= handJITScale
				}
				benchHand(b, handLoop(k.mix, n), m, intLoopSum(k.mix, n), n)
			})
		}
	}
}

// TestIntFastPathJIT records what minivm's JIT does with the int word loop
// (ADR 0004). The hand-assembled i64 loop is the control: it must compile and
// run natively. The spry loops are logged, not required to compile, because
// minivm's translator rejects an i64 operation on a REF_CAST result (the
// cast yields a ref-kind operand), so today the function stays threaded; the
// test fails if a bridge exit ever appears.
func TestIntFastPathJIT(t *testing.T) {
	if runtime.GOARCH != "arm64" {
		t.Skip("the JIT backend is arm64 only")
	}
	t.Run("hand-assembled i64 loop compiles", func(t *testing.T) {
		profiler := prof.New()
		vm, err := vminterp.New(handLoop(false, intLoopN), vminterp.WithThreshold(1), vminterp.WithProfiler(profiler))
		require.NoError(t, err)
		require.NoError(t, vm.Run(context.Background()))
		require.NoError(t, vm.Close())

		compiled, entries, _ := nativeStats(profiler)

		require.Positive(t, compiled)
		require.Positive(t, entries)
	})
	for _, k := range intLoops {
		for _, level := range []int{0, 2} {
			t.Run(fmt.Sprintf("%s/O%d", k.name, level), func(t *testing.T) {
				p, err := compiler.Compile(optimized(t, "bench.py", intLoopSource(k), level), compiler.WithLevel(level))
				require.NoError(t, err)
				profiler := prof.New()

				got := runSpry(t, p, interp.WithJIT(1), interp.WithProfiler(profiler))

				require.Equal(t, strconv.FormatInt(intLoopSum(k.mix, intLoopN), 10)+"\n", got)
				compiled, entries, exits := nativeStats(profiler)
				t.Logf("compiled=%v native entries=%v exits=%v", compiled, entries, exits)
				for _, m := range profiler.Metrics() {
					if strings.Contains(m.Name, "jit") {
						t.Logf("  %s %v %v", m.Name, m.Labels, m.Value)
					}
				}
				require.Zero(t, exits["bridge"], "an operation bridged to Go: %v", exits)
			})
		}
	}
}

func skipUnlessJIT(tb testing.TB, m jitMode) {
	tb.Helper()
	if m.jit >= 0 && runtime.GOARCH != "arm64" {
		tb.Skip("the JIT backend is arm64 only")
	}
}

// runSpry compiles src at level and runs it once on a fresh interpreter,
// returning the printed text.
func runSpry(tb testing.TB, p *interp.Program, opts ...interp.Option) string {
	tb.Helper()
	var out strings.Builder
	vm, err := interp.New(p, append(opts, interp.WithStdout(&out))...)
	require.NoError(tb, err)
	defer vm.Close()
	require.NoError(tb, vm.Run(context.Background()))
	return out.String()
}

func benchSpry(b *testing.B, p *interp.Program, m jitMode) {
	b.Helper()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		vm, err := interp.New(p, interp.WithJIT(m.jit))
		require.NoError(b, err)
		b.StartTimer()
		err = vm.Run(context.Background())
		b.StopTimer()
		require.NoError(b, err)
		require.NoError(b, vm.Close())
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/intLoopN, "ns/iter")
}

func benchHand(b *testing.B, p *program.Program, m jitMode, want int64, n int) {
	b.Helper()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		vm, err := vminterp.New(p, vminterp.WithThreshold(m.jit))
		require.NoError(b, err)
		b.StartTimer()
		err = vm.Run(context.Background())
		b.StopTimer()
		require.NoError(b, err)
		got, perr := vm.Pop()
		require.NoError(b, perr)
		require.Equal(b, vmtypes.I64(want), got)
		require.NoError(b, vm.Close())
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(n), "ns/iter")
}
