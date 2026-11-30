from typing import Any
def mk(n: int) -> tuple[int, ...]:
    return tuple(range(n))
def ext(a: Any, b: Any) -> Any:
    a += b
    return a
t = mk(2)
r = ext(t, mk(1))
print(t, r)
