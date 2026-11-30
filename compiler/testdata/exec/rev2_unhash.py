from typing import Any
def get(a: Any, b: Any) -> Any:
    return a[b]
def isin(a: Any, b: Any) -> Any:
    return a in b
def t(f: Any, x: Any, y: Any) -> None:
    try:
        print(f(x, y))
    except TypeError as e:
        print("TE", e)
    except KeyError as e:
        print("KE", e)
t(get, {1: 2}, [1])
t(isin, [1], {1: 2})
t(get, {1: 2}, {})
t(get, {1: 2}, 3)
