from typing import Any
def mk(n: int) -> tuple[int, ...]:
    return tuple(range(n))
t = mk(3)
x: Any = t
print(x == t, t == x, x != t)
def eq(a: Any, b: Any) -> bool:
    return a == b
print(eq(x, t), eq(t, t), eq(t, x))
def eqt(a: Any, b: tuple[int, ...]) -> bool:
    return a == b
print(eqt(x, t))
print(x == (0, 1, 2), (0, 1, 2) == x)
l = [x]
print(t in l)
