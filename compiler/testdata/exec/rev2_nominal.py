from typing import Any


class V:
    def __init__(self, n: int) -> None:
        self.n = n

    def who(self) -> str:
        return "V"


class W:
    def __init__(self, n: int) -> None:
        self.n = n

    def who(self) -> str:
        return "W"


class U(V):
    pass


def put(o: Any, v: Any) -> None:
    o.n = v


def who(o: Any) -> Any:
    return o.who()


def get(o: Any) -> Any:
    return o.n


def kind(o: Any) -> str:
    if isinstance(o, V):
        return "V"
    if isinstance(o, W):
        return "W"
    return "?"


for o in [V(1), W(2), U(3), 5]:
    print(kind(o))
for o in [V(1), W(2), U(3)]:
    print(who(o), get(o))
w = W(0)
put(w, 9)
print(w.n)
