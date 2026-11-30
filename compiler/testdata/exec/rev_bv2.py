from typing import Any, Callable
class Z:
    def __len__(self) -> int:
        return 0
    def __str__(self) -> str:
        return "Z!"
def app(f: Callable[[Any], Any], x: Any) -> Any:
    return f(x)
print(app(bool, Z()))
print(app(str, Z()))
print(app(len, Z()))
print(sorted(["bb", "a", "ccc"], key=len))
