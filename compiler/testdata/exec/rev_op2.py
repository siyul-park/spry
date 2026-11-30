class A:
    def __init__(self, n):
        self.n = n
    def __lt__(self, o):
        print("A.lt", self.n, o.n)
        return True
    def __gt__(self, o):
        print("A.gt", self.n, o.n)
        return False
    def __eq__(self, o):
        print("A.eq", self.n, o.n)
        return True
class B(A):
    pass
from typing import Any
def lt(a: Any, b: Any) -> Any:
    return a < b
def eq(a, b):
    return a == b
def ne(a, b):
    return a != b
print(lt(A(1), B(2)))
print(eq(A(1), B(2)))
print(ne(A(1), B(2)))
print(lt(A(1), A(2)))
print(lt(A(1), 5) if False else 0)
