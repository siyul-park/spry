def f(xs: list[int]) -> int:
    t = 0
    for x in xs:
        t += x
    return t

def g(xs: list[float]) -> float:
    t = 0.0
    for x in xs:
        t += x
    return t

def h(xs: list[int], i: int) -> int:
    return xs[i]

print(f([1, 2, 3]), g([0.5, 1.5]), h([4, 5], -1), h([4, 5], 0))
print(h([1], 5))
