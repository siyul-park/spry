from typing import Generator


def fib(n: int) -> Generator[int, None, None]:
    a, b = 0, 1
    for _ in range(n):
        yield a
        a, b = b, a + b


def naturals() -> Generator[int, None, None]:
    i = 0
    while True:
        yield i
        i += 1


def evens(limit: int) -> Generator[int, None, None]:
    for x in naturals():
        if x >= limit:
            break
        if x % 2 == 0:
            yield x


def chain(n: int) -> Generator[int, None, int]:
    yield from fib(n)
    yield from evens(n)
    return n


total = 0
for x in fib(10):
    total += x
print(total)
print(list(fib(8)), list(evens(9)), list(chain(4)))
print(list(x * x for x in fib(6)), list(c.upper() for c in "abc"))
a, b = fib(6), fib(6)
print(next(a), next(a), next(b), next(a), next(b))
print(list(a), list(b))
