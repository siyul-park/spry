from typing import Any
def add(a: Any, b: Any) -> Any:
    return a + b
def mul(a: Any, b: Any) -> Any:
    return a * b
def sub1(a: Any) -> Any:
    return a - 1
def lt(a: Any, b: Any) -> Any:
    return a < b
print(add(1, 2.5), add(2.5, 1), add(1.5, 2.5), add(1, 2), add(2**62, 2**62), add(2**63 - 1, 1))
print(mul(3, 0.5), mul(0.5, 3), sub1(2.5), sub1(5), sub1(2**64), add(True, 1.5))
print(add("a", "b"), add(2**70, 1.5), lt(2**53 + 1, float(2**53)), lt(1, 2.5))
