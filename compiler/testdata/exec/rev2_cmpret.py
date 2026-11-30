from typing import Any
class V:
    def __init__(self, n: int) -> None:
        self.n = n
    def __eq__(self, o):
        return 7
    def __lt__(self, o):
        return "yes"
    def __contains__(self, x):
        return 0
def eq(a: Any, b: Any) -> Any:
    return a == b
def lt(a: Any, b: Any) -> Any:
    return a < b
def isin(a: Any, b: Any) -> Any:
    return a in b
#
#
print(isin(1, V(2)))
if lt(V(1), V(2)):
    print("truthy")
