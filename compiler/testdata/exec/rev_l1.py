from typing import Any
def f(r: Any) -> Any:
    return r is True, r is False, r is not True
print(f(True), f(False), f(1), f(None), f("a"))
