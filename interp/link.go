package interp

import (
	"errors"
	"fmt"

	"github.com/siyul-park/minivm/program"

	"github.com/siyul-park/spry/builtins"
)

// ErrLink reports an import that no provider binds, or whose provider has a
// different signature. The error names `module.name`.
var ErrLink = errors.New("interp: link")

// link replaces the placeholder constant of each import in code with the host
// function that rt provides for it. code is a private copy of the program.
func link(code *program.Program, imports []Import, rt *builtins.Runtime) error {
	for _, imp := range imports {
		ext, ok := rt.Lookup(imp.Module, imp.Name)
		if !ok {
			return fmt.Errorf("%w: %s.%s: no such function", ErrLink, imp.Module, imp.Name)
		}
		if !ext.Signature.Equal(imp.Type) {
			return fmt.Errorf("%w: %s.%s: program wants %s, provider has %s", ErrLink, imp.Module, imp.Name, imp.Type, ext.Signature)
		}
		code.Constants[imp.Const] = ext.Func
	}
	return nil
}
