package builtins

import "strings"

// builtinAttrs are the public attributes of the builtin types an any can hold,
// as `dir()` lists them in Python 3.14. A program reaches them through a value
// of unknown type only in code that the compiler refuses (docs/subset.md): an
// attribute read dispatches on the classes of the program.
var builtinAttrs = map[dkind]string{
	dInt:   " as_integer_ratio bit_count bit_length conjugate denominator from_bytes imag is_integer numerator real to_bytes ",
	dFloat: " as_integer_ratio conjugate from_number fromhex hex imag is_integer real ",
	dBool:  " as_integer_ratio bit_count bit_length conjugate denominator from_bytes imag is_integer numerator real to_bytes ",
	dStr:   " capitalize casefold center count encode endswith expandtabs find format format_map index isalnum isalpha isascii isdecimal isdigit isidentifier islower isnumeric isprintable isspace istitle isupper join ljust lower lstrip maketrans partition removeprefix removesuffix replace rfind rindex rjust rpartition rsplit rstrip split splitlines startswith strip swapcase title translate upper zfill ",
	dBytes: " capitalize center count decode endswith expandtabs find fromhex hex index isalnum isalpha isascii isdigit islower isspace istitle isupper join ljust lower lstrip maketrans partition removeprefix removesuffix replace rfind rindex rjust rpartition rsplit rstrip split splitlines startswith strip swapcase title translate upper zfill ",
	dList:  " append clear copy count extend index insert pop remove reverse sort ",
	dTuple: " count index ",
	dDict:  " add clear copy difference difference_update discard fromkeys get intersection intersection_update isdisjoint issubset issuperset items keys pop popitem remove setdefault symmetric_difference symmetric_difference_update union update values ",
}

// IsBuiltinAttr reports whether name is an attribute of some builtin type
// that an any can hold.
func IsBuiltinAttr(name string) bool {
	for _, names := range builtinAttrs {
		if strings.Contains(names, " "+name+" ") {
			return true
		}
	}
	return false
}

func hasBuiltinAttr(k dkind, name string) bool {
	return strings.Contains(builtinAttrs[k], " "+name+" ")
}
