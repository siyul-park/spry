from typing import Any
def run(a: Any, b: Any) -> None:
    try:
        a **= b
        print(a)
    except TypeError as e:
        print("TE", e)
    try:
        a //= b
        print(a)
    except TypeError as e:
        print("TE", e)
    try:
        a @= b
        print(a)
    except TypeError as e:
        print("TE", e)
    try:
        a |= b
        print(a)
    except TypeError as e:
        print("TE", e)
run("s", 2)
run({1: 2}, {3: 4})
