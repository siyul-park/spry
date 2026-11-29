from typing import Generator


def numbers(limit: int) -> Generator[int, None, None]:
    i = 0
    while i < limit:
        if i == 3:
            raise ValueError("three")
        yield i
        i += 1


def guarded() -> Generator[int, None, None]:
    yield 1
    yield 2


def consume(limit: int) -> int:
    total = 0
    try:
        for n in numbers(limit):
            total += n
    except ValueError as e:
        print("caught", e)
        total = -total
    return total


print(consume(2))
print(consume(10))

g = guarded()
print(next(g))
print(next(g))
try:
    next(g)
except StopIteration as e:
    print("stop", e.value)

h = numbers(0)
try:
    next(h)
except StopIteration:
    print("empty")
try:
    next(h)
except StopIteration:
    print("still done")

for step in range(2):
    try:
        print(len(list(numbers(5))))
    except ValueError:
        print("list failed")
