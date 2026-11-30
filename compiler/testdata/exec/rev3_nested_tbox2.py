from typing import Any
def mk(n: int) -> tuple[int, ...]:
    return tuple(range(n))
def show(x: Any) -> str:
    return "tuple" if isinstance(x, tuple) else "other"
t = mk(3)
x: Any = t
r = x == t
print(r)
print(x == t)
print(show(t))
print(len([show(t)]))
print(str(show(t)))
print(abs(len(show(t))))
s = show(t)
print(s)
print([show(t)])
print(f"{show(t)}")
