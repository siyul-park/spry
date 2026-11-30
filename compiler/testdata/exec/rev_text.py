from typing import Any


class Q:
    def __repr__(self):
        return "Q!"


class S:
    def __str__(self):
        return "S?"


def show(x: Any, r: bool = True):
    print(x)
    if r:
        print(repr(x))
    print(str(x))
    print(f"{x}")


show(Q())
show(S(), False)
show([1, "a"])
show(3)
