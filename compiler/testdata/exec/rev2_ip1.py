from typing import Any
def run(a: Any, b: Any) -> None:
    alias = a
    try:
        a += b
        print(a, alias, a is alias)
    except TypeError as e:
        print("TE", e)
run([1], [2])
run([1], (2, 3))
run([1], "ab")
run([1], 5)
run((1,), (2,))
run("a", "b")
run("a", 1)
run(1, "a")
run(1, 2.5)
