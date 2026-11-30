from typing import Any
class C:
    def __contains__(self, x):
        return x == 3
    def __getitem__(self, i):
        return i * 2
def has(c: Any, x: Any) -> Any:
    return x in c
def gi(c: Any, i: Any) -> Any:
    return c[i]
print(has(C(), 3), has(C(), 4), has([1, 3], 3), has("abc", "b"), has({1: 2}, 1))
print(gi(C(), 5), gi([1, 2], 1), gi("ab", -1), gi({1: "x"}, 1))
try:
    has(5, 1)
except TypeError as e:
    print(e)
try:
    gi(5, 1)
except TypeError as e:
    print(e)
try:
    gi(None, 1)
except TypeError as e:
    print(e)
