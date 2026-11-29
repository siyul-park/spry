// Package builtins implements the Python object model and the builtin types
// and functions on top of minivm: the bigint slow path, str, list, dict and
// tuple, the exception hierarchy, and builtins exposed as host functions.
//
// Input: none (registered with the minivm interpreter). Output: host
// functions and class descriptors that interp binds to the imports of compiled programs.
// Allowed spry imports: none of the pipeline stages; it may import
// github.com/siyul-park/minivm.
//
// FunctionType returns the minivm function type of a Signature, which interp
// checks the imports and exports of a program against.
//
// A Runtime holds the per-interpreter state (the hash-consing table of
// bigints and the writer of print) and the extern table: Lookup returns the
// Signature and the minivm host function of an import by module and name.
// Python-visible imports use the module and the name the stub gives them
// (`builtins`, `len#0`). The typed fast paths and the int slow path that the
// compiler selects by operand type are not visible to Python and live in
// reserved modules, one per operand type:
//
//	spry.int    add sub mul floordiv mod pow lshift rshift and or xor neg abs invert clamp62
//	            eq ne lt le gt ge str parse parsebase hash tofloat truediv index
//	spry.str    len print write writeall dflt repr index slice contains mul chr chars split join replace
//	            startswith endswith find strindex count center ljust rjust zfill upper lower
//	            capitalize title strip lstrip rstrip isdigit isalpha isspace ord chrint
//	spry.seq    slice add mul eq contains count index pop insert extend reverse sort unpack
//	spry.repr   value
//	spry.fmt    int float str
//	spry.float  str truediv floordiv mod pow toint parse
//	spry.math   sqrt sin cos tan atan atan2 exp log log2 log10 logdiv logi log2i log10i pow floor ceil isqrt
//	spry.bool   str
//	spry.none   str
//	spry.object noattr repr raise
//
// An int is an int word (ADR 0004): an i64 word, or a ref to a Bigint. A host
// function reads one with Int and returns one from NewInt, which returns an
// i64 word whenever the value fits int64. Parameters are borrowed for the
// call and each KindRef result is one reference owned by the VM. A failure
// is a *Raise (a builtin exception by class name and message) or an
// *Exception (an instance built by compiled code, whose reference the
// recovering code releases).
package builtins
