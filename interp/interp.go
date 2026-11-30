package interp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	vminterp "github.com/siyul-park/minivm/interp"
	"github.com/siyul-park/minivm/prof"

	"github.com/siyul-park/spry/builtins"
)

// Interpreter runs one Program. It is owned by one goroutine, like minivm's.
type Interpreter struct {
	vm      *vminterp.Interpreter
	program *Program
	config  config
	rt      *builtins.Runtime
	funcs   map[int]int // heap address of a function → index in Program.Funcs
	lines   map[string][]string
	exports map[string]*export
	// ran is set once Run has finished; calling is set during a Call, whose
	// root frame is not Python's.
	ran, calling bool
	blank        int // heap address of the empty string that clears a str argument
}

// Option configures an Interpreter.
type Option func(*config)

type config struct {
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	args   []string
	env    []string
	fuel   uint64
	jit    int
	prof   *prof.Profiler
	source func(file string) ([]byte, bool)
}

// RecursionLimit is CPython's default recursion limit. It is the number of
// minivm frames, the top-level code included; a deeper call is RecursionError.
const RecursionLimit = 1000

// DefaultThreshold is the JIT threshold an interpreter uses unless
// WithThreshold says otherwise: threaded only, because minivm's JIT returns
// wrong values for code spry emits (minivm#400, minivm#403). It becomes 0
// (automatic) once both are fixed in the pinned minivm.
const DefaultThreshold = -1

// stackSlots is the operand stack of the minivm interpreter; running out of
// it is also RecursionError.
const stackSlots = 1 << 18

// WithStdin sets the standard input; the default is empty.
func WithStdin(r io.Reader) Option {
	return func(c *config) { c.stdin = r }
}

// WithStdout sets the writer of print; the default discards.
func WithStdout(w io.Writer) Option {
	return func(c *config) { c.stdout = w }
}

// WithStderr sets the standard error; the default discards.
func WithStderr(w io.Writer) Option {
	return func(c *config) { c.stderr = w }
}

// WithArgs sets sys.argv.
func WithArgs(args []string) Option {
	return func(c *config) { c.args = args }
}

// WithEnv sets os.environ as `KEY=value` entries.
func WithEnv(env []string) Option {
	return func(c *config) { c.env = env }
}

// WithFuel limits execution to about n instructions; zero is unlimited.
func WithFuel(n uint64) Option {
	return func(c *config) { c.fuel = n }
}

// WithThreshold is minivm's WithThreshold: when the JIT compiles. 0 is
// automatic; n > 0 compiles a function after n calls and a loop after n back
// edges; n < 0 disables the JIT, leaving the threaded interpreter. The
// default is DefaultThreshold. The JIT needs a backend for runtime.GOARCH
// (arm64 today).
func WithThreshold(n int) Option {
	return func(c *config) { c.jit = n }
}

// WithProfiler attaches a minivm profiler, which reports samples and, with the
// JIT on, its compiles, native entries and exits.
func WithProfiler(p *prof.Profiler) Option {
	return func(c *config) { c.prof = p }
}

// WithSource sets how a traceback reads the text of file, as CPython's
// linecache does. The default reads the file from disk; a file that cannot be
// read leaves the frame without a source line.
func WithSource(read func(file string) ([]byte, bool)) Option {
	return func(c *config) { c.source = read }
}

// New links p and creates the interpreter for it. The imports are bound to the
// builtins provider; one that it lacks, or has with another signature, is
// ErrLink.
func New(p *Program, opts ...Option) (*Interpreter, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: nil program", ErrProgram)
	}
	cfg := config{stdin: strings.NewReader(""), stdout: io.Discard, stderr: io.Discard, source: readFile, jit: DefaultThreshold}
	for _, opt := range opts {
		opt(&cfg)
	}

	code := p.code.Clone()
	rt := builtins.NewRuntime(cfg.stdout)
	i := &Interpreter{program: p, config: cfg, rt: rt, funcs: map[int]int{}, lines: map[string][]string{}}
	i.bindExceptions(rt)
	if err := link(code, p.Imports, rt); err != nil {
		return nil, err
	}
	if err := i.bindExports(code); err != nil {
		return nil, err
	}
	vmOpts := []vminterp.Option{vminterp.WithFrame(RecursionLimit), vminterp.WithStack(stackSlots), vminterp.WithThreshold(cfg.jit)}
	if cfg.prof != nil {
		vmOpts = append(vmOpts, vminterp.WithProfiler(cfg.prof))
	}
	if cfg.fuel > 0 {
		vmOpts = append(vmOpts, vminterp.WithFuel(cfg.fuel))
	}
	vm, err := vminterp.New(code, vmOpts...)
	if err != nil {
		return nil, fmt.Errorf("interp: %w", err)
	}

	i.vm = vm
	names := map[int]string{}
	for idx, f := range p.Funcs {
		if f.Const == -1 {
			i.funcs[0] = idx
			continue
		}
		w, err := vm.Const(f.Const)
		if err != nil {
			_ = vm.Close()
			return nil, fmt.Errorf("interp: %w", err)
		}
		i.funcs[w.Ref()] = idx
		names[w.Ref()] = f.QualName
	}
	rt.SetFuncNames(names)
	return i, nil
}

// Run executes the top-level code and returns nil when it finishes, an *Exit
// for SystemExit, or an *Exception for any other Python exception that
// escapes it. Any other failure (fuel exhausted, context cancelled, heap
// limit) is returned wrapped, keeping minivm's sentinel for errors.Is.
func (i *Interpreter) Run(ctx context.Context) error {
	err := i.vm.Run(ctx)
	if err == nil {
		i.ran = true
		return nil
	}
	return i.translate(ctx, err)
}

// Close releases the minivm interpreter. It is idempotent.
func (i *Interpreter) Close() error {
	return i.vm.Close()
}

func readFile(file string) ([]byte, bool) {
	b, err := os.ReadFile(file)
	return b, err == nil
}

// isLimit reports whether err ends the run without being a Python exception.
func isLimit(ctx context.Context, err error) bool {
	if errors.Is(err, vminterp.ErrFuelExhausted) || errors.Is(err, vminterp.ErrHeapExhausted) {
		return true
	}
	return ctx != nil && ctx.Err() != nil && errors.Is(err, ctx.Err())
}
