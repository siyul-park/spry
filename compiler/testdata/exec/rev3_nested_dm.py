from typing import Any
def ior(a: Any, b: Any) -> Any:
    alias = a
    a |= b
    return alias is a, alias
d = {1: 2}
print(ior(d, {3: 4}), d)
def iadd(a: Any, b: Any) -> Any:
    a += b
    return a
l = [1]
print(iadd(l, [2]), l)
print(iadd(l, (3,)), l)
t = (1, 2)
print(iadd(t, (3,)), t)
def mk(n: int) -> tuple[int, ...]:
    return tuple(range(n))
v = mk(2)
print(iadd(v, v), v)
print(iadd("a", "b"))
try:
    print(iadd(t, [3]))
except TypeError as e:
    print("TE", e)
def imul(a: Any, b: Any) -> Any:
    a *= b
    return a
print(imul(v, 2), v, imul(l, 2), l)
