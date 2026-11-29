def total(xs: list[int]) -> int:
    t = 0
    for x in xs:
        t += x
    return t


xs = [7] * 1000000
print(total(xs))
