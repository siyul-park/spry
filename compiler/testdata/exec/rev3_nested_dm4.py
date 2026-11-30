from typing import Any
def show(x: Any) -> str:
    return "tuple" if isinstance(x, tuple) else "other"
def mk(n: int) -> tuple[int, ...]:
    return tuple(range(n))
t = mk(2)
xs: list[str] = []
xs.append(show(t))
print(xs)
print("-".join([show(t), show(t)]))
d = {"tuple": 1, "other": 2}
print(d.get(show(t)))
print(max(show(t), "a"))
