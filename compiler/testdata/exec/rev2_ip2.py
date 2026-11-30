from typing import Any
def run(a: Any, b: Any) -> None:
    alias = a
    try:
        a *= b
        print(a, alias, a is alias)
    except TypeError as e:
        print("TE", e)
run([1], 2)
run([1], "x")
run("ab", 2)
