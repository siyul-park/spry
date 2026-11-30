from typing import Any, Callable
class P:
    def __init__(self) -> None:
        self.a = 1
        self.b = 2
class E:
    pass
def app(f: Callable[[Any], Any], x: Any) -> Any:
    return f(x)
print(app(bool, E()))
print(app(bool, []))
print(app(len, "abc"))
try:
    print(app(len, P()))
except TypeError as e:
    print("TE", e)
print(app(str, 5))
print(app(abs, -3))
