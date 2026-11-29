from typing import Any

a: dict[Any, str] = {}
a[1] = "int"
a[True] = "bool"
a["s"] = "str"
a[2**70] = "big"
a[2**69 * 2] = "big2"
print(len(a), a[1], a["s"], a[2**70], 1 in a, True in a, 2 in a)
f: dict[float, int] = {}
f[0.0] = 1
f[-0.0] = 2
f[1.5] = 3
print(len(f), f[0.0], f[-0.0])
b: dict[bool, int] = {}
b[True] = 1
b[False] = 2
b[True] += 5
print(b)
