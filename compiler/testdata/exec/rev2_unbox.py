from typing import Any, Callable


class P:
    def __init__(self) -> None:
        self.v = 1


def inc(n: int) -> int:
    return n + 1


def half(x: float) -> float:
    return x / 2


def name(s: str) -> str:
    return s.upper()


def size(xs: list[int]) -> int:
    return len(xs)


def call(f: Any, x: Any) -> Any:
    return f(x)


def tried(f: Any, x: Any) -> None:
    try:
        print(call(f, x))
    except TypeError:
        print("TypeError")


tried(inc, 1)
tried(inc, True)
tried(inc, "s")
tried(half, 3)
tried(half, "s")
tried(name, "ab")
tried(size, [1, 2])

