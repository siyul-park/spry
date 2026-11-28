def total(xs: list[int]) -> int:
    t = 0
    for x in xs:
        t += x
    return t


def mean_sq(xs: list[float]) -> float:
    s = 0.0
    for x in xs:
        s += x * x
    return s


def pick(xs: list[float], i: int) -> float:
    return xs[i]


def first_two(xs: list[int]) -> int:
    a, b = xs
    return a + b


print(total([1, 2, 3]), mean_sq([1.5, 2.0]), pick([0.5, 1.5], -1), first_two([4, 5]))
