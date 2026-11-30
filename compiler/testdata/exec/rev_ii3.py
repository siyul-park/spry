from typing import Any
def show(x: Any) -> None:
    print(isinstance(x, list), isinstance(x, int))
show(3)
show([1])
