from typing import Any


def f(x: Any) -> str:
    y: str | None = x
    if y is None:
        return "none"
    return y + "!"


print(f("s"), f(None))
