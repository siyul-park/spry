from typing import Callable


def inc(a: int) -> int:
    return a + 1


def twice(f: Callable[[int], int], x: int) -> int:
    return f(f(x))


def apply_all(f: Callable[[int], int], n: int) -> int:
    total = 0
    for i in range(n):
        total += f(i)
    return total


class Box:
    def __init__(self, v):
        self.v = v

    def get(self):
        return self.v


def fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)


def call_any(f, x):
    return f(x)


print(twice(inc, 1))
print(apply_all(inc, 5))
print(twice(lambda a: a * 3, 2))
print(call_any(inc, 4), call_any(len, "abc"), call_any(abs, -3))
print(call_any(fib, 10))
print(max(["bb", "a", "ccc"], key=len), min(["bb", "a", "ccc"], key=len))
print(sorted(["bb", "a", "ccc"], key=len))
f = len
print(f("abcd"))
g = Box(7).get
print(g())
try:
    twice(5, 1)
except TypeError as e:
    print(e)
try:
    call_any(5, 1)
except TypeError as e:
    print(e)
