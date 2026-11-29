def dot(xs: list[float], ys: list[float]) -> float:
    s = 0.0
    for i in range(len(xs)):
        s += xs[i] * ys[i]
    return s


def fill(xs: list[int]) -> int:
    for i in range(len(xs)):
        xs[i] = i
    return len(xs)


def last(xs: list[int]) -> int:
    return xs[-1]


def at(xs: list[int], i: int) -> int:
    return xs[i]


print(dot([1.0, 2.0], [3.0, 4.0]), fill([0, 0, 0]), last([1, 2]), at([5, 6], 1))
