def dot(xs: list[int], ys: list[int]) -> int:
    total = 0
    for i in range(len(xs)):
        total += xs[i] * ys[i]
    return total


print(dot([1, 2, 3], [4, 5, 6]))
