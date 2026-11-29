package compiler_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/siyul-park/minivm/prof"
	"github.com/stretchr/testify/require"

	"github.com/siyul-park/spry/interp"
)

// jitMode is how a benchmark configures the minivm tiers.
type jitMode struct {
	name string
	jit  int // interp.WithThreshold: -1 threaded only, 1 compile at once
}

var jitModes = []jitMode{{"threaded", -1}, {"jit", 1}}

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

// TestReferenceJIT records what minivm's JIT does with each kernel (ADR 0004):
// spry's O2 program and the reference are run with the JIT compiling at once
// and the functions and loops compiled, native entries and exits are logged.
// Both must print what CPython prints, and spry's program must not bridge to
// Go more often per native entry than the reference does (a string operation
// bridges in both) when both entered native code in the run.
func TestReferenceJIT(t *testing.T) {
	if runtime.GOARCH != "arm64" {
		t.Skip("the JIT backend is arm64 only")
	}
	for _, k := range kernels {
		t.Run(k.name, func(t *testing.T) {
			bridges := map[string]float64{}
			for _, which := range []string{"spry-O2", "reference"} {
				p := referenceKernel(t, k.name)
				if which == "spry-O2" {
					p = compileKernel(t, k.name, 2)
				}
				profiler := prof.New()

				got := output(t, p, interp.WithThreshold(1), interp.WithProfiler(profiler))

				require.Equal(t, recordedKernel(t, k.name), got+"exit: 0\n", which)
				compiled, entries, exits := nativeStats(profiler)
				// Tier-up is asynchronous, so a run may compile without entering
				// native code; compare bridges per native entry, and only when both
				// programs ran natively.
				if entries > 0 {
					bridges[which] = exits["bridge"] / entries
				}
				t.Logf("%s: compiled=%v native entries=%v exits=%v", which, compiled, entries, exits)
				for _, m := range profiler.Metrics() {
					if strings.Contains(m.Name, "jit") {
						t.Logf("  %s %v %v", m.Name, m.Labels, m.Value)
					}
				}
			}
			spry, sok := bridges["spry-O2"]
			ref, rok := bridges["reference"]
			if !sok || !rok {
				t.Log("not compared: a program did not enter native code in this run")
				return
			}
			require.LessOrEqual(t, spry, ref, "spry bridges to Go more per native entry than the reference")
		})
	}
}

// BenchmarkReference runs each kernel as spry's O2 program and as its
// reference program (docs/benchmarks.md), threaded and under the JIT. The
// result of a sub-benchmark (ns/op) is the time of one run of the spry
// program; the metrics are the same for the reference (ref-ns/op), their ratio
// (spry/ref) and the functions and loops the JIT compiled for each (spry-jit,
// ref-jit).
func BenchmarkReference(b *testing.B) {
	for _, k := range kernels {
		spry, ref := compileKernel(b, k.name, 2), referenceKernel(b, k.name)
		want := recordedKernel(b, k.name)
		for _, m := range jitModes {
			b.Run(k.name+"/"+m.name, func(b *testing.B) {
				skipUnlessJIT(b, m)
				require.Equal(b, want, output(b, spry, interp.WithThreshold(m.jit))+"exit: 0\n")
				require.Equal(b, want, output(b, ref, interp.WithThreshold(m.jit))+"exit: 0\n")
				var refTime time.Duration
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					b.StopTimer()
					refTime += runOnce(b, ref, interp.WithThreshold(m.jit))
					vm, err := interp.New(spry, interp.WithThreshold(m.jit))
					require.NoError(b, err)
					b.StartTimer()
					err = vm.Run(context.Background())
					b.StopTimer()
					require.NoError(b, err)
					require.NoError(b, vm.Close())
				}
				spryNS := float64(b.Elapsed().Nanoseconds()) / float64(b.N)
				refNS := float64(refTime.Nanoseconds()) / float64(b.N)
				b.ReportMetric(refNS, "ref-ns/op")
				b.ReportMetric(spryNS/refNS, "spry/ref")
				if m.jit >= 0 {
					b.ReportMetric(jitCompiled(b, spry), "spry-jit")
					b.ReportMetric(jitCompiled(b, ref), "ref-jit")
				}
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

// runOnce runs p once on a fresh interpreter and returns the time of Run.
func runOnce(tb testing.TB, p *interp.Program, opts ...interp.Option) time.Duration {
	tb.Helper()
	vm, err := interp.New(p, opts...)
	require.NoError(tb, err)
	start := time.Now()
	err = vm.Run(context.Background())
	elapsed := time.Since(start)
	require.NoError(tb, err)
	require.NoError(tb, vm.Close())
	return elapsed
}

// jitCompiled is the number of functions and loops the JIT compiled in one
// run of p.
func jitCompiled(tb testing.TB, p *interp.Program) float64 {
	tb.Helper()
	profiler := prof.New()
	output(tb, p, interp.WithThreshold(1), interp.WithProfiler(profiler))
	compiled, _, _ := nativeStats(profiler)
	return compiled
}
