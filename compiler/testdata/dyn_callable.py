from typing import Callable


def inc(a: int) -> int:
    return a + 1


def apply_all(f: Callable[[int], int], n: int) -> int:
    total = 0
    for i in range(n):
        total += f(i)
    return total


print(apply_all(inc, 10))
