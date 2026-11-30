from typing import Any
def ext(a: Any, b: Any) -> Any:
    a += b
    return a
l = [1]
r = ext(l, [2])
print(l, r, r is l)
class V:
    def __init__(self, n):
        self.n = n
    def __iadd__(self, o):
        self.n += o
        return self
v = V(1)
print(ext(v, 5) is v, v.n)
