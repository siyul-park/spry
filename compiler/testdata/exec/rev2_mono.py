from typing import Any
class A:
    def __init__(self) -> None:
        self.x = 1
class B:
    def __init__(self) -> None:
        self.y = 2
def get(o: Any) -> Any:
    return o.x
print(get(A()))
try:
    print(get(B()))
except AttributeError as e:
    print("AE", e)
