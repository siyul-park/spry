from typing import Any
class A: pass
class B(A): pass
class C: pass
def f(x: Any):
    return isinstance(x, (A, C)), isinstance(x, (int, C)), isinstance(x, A)
print(f(B()), f(C()), f(3), f("s"))
def g(x: Any, y: Any):
    return x(y)
def one(a: int) -> int:
    return a
try:
    g(one, 1)
    print(g(one, 1))
except TypeError as e:
    print("TE", e)
def two(a: Any, b: Any):
    return a(b)
def zero() -> int:
    return 1
try:
    print(two(zero, 1))
except TypeError as e:
    print("TE", e)
