from typing import Any
def show(x: Any) -> None:
    print(isinstance(x, int), isinstance(x, float), isinstance(x, str))
show(3)
show(2**70)
show(2.5)
show("s")
show(True)
