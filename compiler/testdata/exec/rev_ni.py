from typing import Any
class A:
    def __add__(self, o):
        return NotImplemented
    def __eq__(self, o):
        return NotImplemented
class B:
    def __radd__(self, o):
        return NotImplemented
def add(a: Any, b: Any) -> Any:
    return a + b
def eq(a: Any, b: Any) -> Any:
    return a == b
try:
    add(A(), B())
except TypeError as e:
    print(e)
a = A()
print(eq(a, a), eq(a, A()), eq(a, 1))
