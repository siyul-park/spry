from typing import Any
def s(x: Any, y: Any) -> Any:
    return x ** y
print(s(2, -1), s(2, 100), s(0, -1) if False else 0)
try:
    s(0, -1)
except ZeroDivisionError as e:
    print(e)
