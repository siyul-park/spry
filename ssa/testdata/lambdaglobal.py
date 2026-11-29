# CPython 3.14 prints 7: the lambda reads the module global k.
from typing import Callable

k = 3


def apply(f: Callable[[int], int], x: int) -> int:
    return f(x)


print(apply(lambda v: v + k, 4))
