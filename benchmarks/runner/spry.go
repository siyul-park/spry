package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/siyul-park/spry/benchmarks"
	"github.com/siyul-park/spry/compiler"
	"github.com/siyul-park/spry/interp"
	"github.com/siyul-park/spry/optimize"
	"github.com/siyul-park/spry/parser"
	"github.com/siyul-park/spry/ssa"
	"github.com/siyul-park/spry/token"
	"github.com/siyul-park/spry/types"
)

type spry struct {
	// compiled caches the program of the last fixture, so the threaded and JIT
	// columns of one row share a single compile.
	name string
	prog *interp.Program
	err  error
}

// optLevel is the SSA optimizer and backend level, the default of `spry`.
const optLevel = 2

// detail matches "op (what)", the shape of a backend diagnostic, so the status
// shows what rather than the instruction name.
var detail = regexp.MustCompile(`^\w+ \((.*)\)$`)

// Spry compiles each fixture through the whole spry pipeline once and runs the
// program on a fresh interpreter per sample.
func Spry() Runner {
	return &spry{}
}

func (s *spry) Name() string {
	return "spry"
}

func (s *spry) Modes() []string {
	return tiers()
}

func (s *spry) Available() error {
	return nil
}

func (s *spry) Version(context.Context) string {
	return moduleVersion("github.com/siyul-park/spry")
}

func (s *spry) Run(ctx context.Context, fixture benchmarks.Fixture, mode string, o Options) (Result, error) {
	prog, err := s.program(fixture)
	if err != nil {
		return Result{}, err
	}
	threshold := threshold(mode)
	var out bytes.Buffer
	fastest, err := best(o, func() (time.Duration, error) {
		out.Reset()
		vm, err := interp.New(prog, interp.WithThreshold(threshold), interp.WithStdout(&out))
		if err != nil {
			return 0, err
		}
		defer vm.Close()
		start := time.Now()
		err = vm.Run(ctx)
		return time.Since(start), err
	})
	return Result{Output: out.String(), Best: fastest}, err
}

func (s *spry) program(fixture benchmarks.Fixture) (*interp.Program, error) {
	if s.name != fixture.Name {
		s.name = fixture.Name
		s.prog, s.err = compile(fixture)
	}
	return s.prog, s.err
}

// compile runs the pipeline of the command line on the fixture. A failure of
// any stage is ErrUnsupported: the kernel is outside what spry lowers yet.
func compile(fixture benchmarks.Fixture) (*interp.Program, error) {
	name := fixture.Name + ".py"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, strings.NewReader(fixture.Driver()))
	if err != nil {
		return nil, unsupported("PARSE", err)
	}
	mod, info, err := types.Check(fset, name, file)
	if err != nil {
		return nil, unsupported("TYP", err)
	}
	prog, err := ssa.Build(fset, mod, info)
	if err != nil {
		return nil, unsupported("SSA", err)
	}
	if err := optimize.Run(prog, optLevel); err != nil {
		return nil, unsupported("OPT", err)
	}
	out, err := compiler.Compile(prog, compiler.WithLevel(optLevel))
	if err != nil {
		return nil, unsupported("GEN", err)
	}
	return out, nil
}

// unsupported wraps err as ErrUnsupported with a one-line reason: the stage
// code and the innermost detail of the message.
func unsupported(stage string, err error) error {
	msg := err.Error()
	if i := strings.Index(msg, "GEN: "); i >= 0 {
		msg = msg[i+len("GEN: "):]
	}
	if i := strings.LastIndex(msg, ": "); i >= 0 && errors.Is(err, compiler.ErrGen) {
		msg = msg[i+2:]
	}
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	msg = strings.TrimSuffix(msg, " is not supported yet")
	if m := detail.FindStringSubmatch(msg); m != nil {
		msg = m[1]
	}
	return fmt.Errorf("%w: %s: %s", ErrUnsupported, stage, msg)
}

// tiers lists the minivm execution tiers: the JIT backend is arm64 only.
func tiers() []string {
	if runtime.GOARCH == "arm64" {
		return []string{"threaded", "jit"}
	}
	return []string{"threaded"}
}

// threshold is interp.WithThreshold for a tier: -1 never compiles, 1 compiles at once.
func threshold(mode string) int {
	if mode == "jit" {
		return 1
	}
	return -1
}

// moduleVersion is the version of a dependency in the build, or "workspace"
// for the main module and modules replaced by go.work.
func moduleVersion(path string) string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, dep := range info.Deps {
		if dep.Path == path && dep.Version != "(devel)" && (dep.Replace == nil || dep.Replace.Version != "") {
			return dep.Version
		}
	}
	return "workspace"
}
