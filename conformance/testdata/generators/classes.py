from typing import Generator


class Bag:
    def __init__(self, items: list[int]) -> None:
        self.items = items

    def each(self) -> Generator[int, None, None]:
        for it in self.items:
            yield it * 2


def make(step: int) -> list[int]:
    out: list[int] = []

    def gen() -> Generator[int, None, None]:
        for i in range(3):
            yield i * step

    g = gen()
    out.append(next(g))
    step = 5
    for v in g:
        out.append(v)
    return out


print(list(Bag([1, 2, 3]).each()), make(2))
