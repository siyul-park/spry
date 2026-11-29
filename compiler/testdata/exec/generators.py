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


def squares(n: int) -> Generator[int, None, None]:
    for x in fib(n):
        yield x * x


def chain(n: int) -> Generator[int, None, int]:
    yield from fib(n)
    yield from evens(n)
    return n


def delegating() -> Generator[int, None, int]:
    r = yield from chain(4)
    yield r * 100
    return r


def words() -> Generator[str, None, None]:
    yield "a"
    yield "bb"
    yield "ccc"


def halves(n: int) -> Generator[float, None, None]:
    for i in range(n):
        yield i / 2


def pairs(n: int) -> Generator[tuple[int, int], None, None]:
    for i in range(n):
        yield i, i * i


def echo() -> Generator[int, int, str]:
    total = 0
    while total < 10:
        got: int = yield total
        total += got
    return "done"


def counter() -> Generator[int, None, None]:
    n = 0

    def bump() -> int:
        nonlocal n
        n += 10
        return n

    for _ in range(3):
        yield bump()


class Bag:
    def __init__(self, items: list[int]) -> None:
        self.items = items

    def each(self) -> Generator[int, None, None]:
        for it in self.items:
            yield it * 2


def reading(base: int) -> Generator[int, None, None]:
    for i in range(3):
        yield base + i


def nonlocal_reader() -> list[int]:
    step = 1
    out: list[int] = []

    def gen() -> Generator[int, None, None]:
        for i in range(3):
            yield i * step

    g = gen()
    out.append(next(g))
    step = 5
    out.append(next(g))
    step = 7
    for v in g:
        out.append(v)
    return out


def total(n: int) -> int:
    t = 0
    for x in fib(n):
        t += x
    return t


print(total(10))
print(list(fib(10)))
print(list(evens(10)))
print(list(squares(6)))
print(list(chain(5)))
print(list(delegating()))
print(list(words()), list(halves(4)), list(pairs(3)))
print(list(x + 1 for x in fib(6)), list(c.upper() for c in words()))
print(tuple(x for x in range(3)), set(x % 3 for x in range(10)))
print(list(counter()), list(Bag([1, 2, 3]).each()), list(Bag([4, 5]).each()))
print(list(reading(10)), nonlocal_reader())

a, b = fib(8), fib(8)
print(next(a), next(a), next(b), next(a), next(b), next(a))
print(list(a), list(b))
xs, ys = naturals(), naturals()
for _ in range(3):
    print(next(xs), next(ys) * 10)
print(next(xs, -1))
e = echo()
print(next(e), e.send(3), e.send(4))
done = fib(0)
print(next(done, "empty"), next(done, "empty"))
g3 = (x for x in range(2))
print(list(g3), list(g3), next(g3, "gone"))
print([y for x in fib(5) for y in (x, -x)])
print({x: x * x for x in fib(5)}, {x for x in fib(6)})
nested = (i * i for i in range(4))
print(list(nested))
