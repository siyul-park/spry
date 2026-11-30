from typing import Any
class P:
    pass
def add(a: Any, b: Any) -> Any:
    return a + b
def mul(a: Any, b: Any) -> Any:
    return a * b
def t(f: Any, x: Any, y: Any) -> None:
    try:
        print(f(x, y))
    except TypeError as e:
        print("TE", e)
t(add, "a", P()); t(add, [1], P()); t(mul, "a", P()); t(mul, P(), 2.5); t(add, P(), P()); t(add, (1,), P())
