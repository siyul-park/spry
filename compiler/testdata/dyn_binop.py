from typing import Any


class V:
    def __init__(self, n):
        self.n = n

    def __add__(self, o):
        if isinstance(o, V):
            return V(self.n + o.n)
        return NotImplemented

    def __radd__(self, o):
        return V(o + self.n)


def add(a: Any, b: Any):
    return a + b


print(add(V(1), V(2)).n)
print(add(5, V(1)).n)
print(add(1, 2))
print(add("a", "b"))
print(add([1], [2]))
