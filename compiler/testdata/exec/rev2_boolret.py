from typing import Any
class N:
    def __bool__(self):
        return 0
class L:
    def __len__(self):
        return "x"
def t(x: Any) -> bool:
    return not x
try:
    pass
except TypeError as e:
    print("TE", e)
try:
    print(t(L()))
except TypeError as e:
    print("TE", e)
