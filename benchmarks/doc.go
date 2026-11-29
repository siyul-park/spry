// Package benchmarks embeds the benchmark fixtures: Python kernels that define
// run(), each with minivm's hand-written program for the same kernel.
//
// The fixtures are vendored from https://github.com/siyul-park/minivm at the
// commit recorded in fixtures/SOURCE; `make fixtures` re-fetches them. Each
// <name>.expected holds what print(run()) prints under CPython 3.14.
//
// Allowed spry imports: none. Subpackages runner and bench import spry and
// minivm to measure them.
package benchmarks
