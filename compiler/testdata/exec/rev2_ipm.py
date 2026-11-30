from typing import Any
class P:
    pass
def run(a: Any, b: Any) -> None:
    try:
        a += b
    except TypeError as e:
        print("TE", e)
    try:
        a @= b
    except TypeError as e:
        print("TE", e)
    try:
        a -= b
    except TypeError as e:
        print("TE", e)
run(P(), 1)
run(1, P())
run(None, 1)
run([1], 1.5)
