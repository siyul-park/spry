from typing import Generator


def count(n: int) -> Generator[int, None, int]:
    i = 0
    while i < n:
        yield i
        i += 1
    return n


def total(n: int) -> int:
    t = 0
    for x in count(n):
        t += x
    return t


def squares(xs: list[int]) -> Generator[int, None, None]:
    return (x * x for x in xs)


def first(n: int) -> int:
    return next(count(n), -1)


print(total(5), first(3), first(0))
for s in squares([1, 2, 3]):
    print(s)
