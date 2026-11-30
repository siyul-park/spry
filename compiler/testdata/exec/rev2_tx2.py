from typing import Any
class Bad:
    def __str__(self):
        return 5
def show(x: Any) -> None:
    try:
        print(str(x))
    except TypeError as e:
        print("TE", e)
show(Bad())
