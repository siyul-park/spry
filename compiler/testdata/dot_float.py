def dot(xs: list[float], ys: list[float]) -> float:
    s = 0.0
    for i in range(len(xs)):
        s += xs[i] * ys[i]
    return s


xs = [0.5] * 1000000
ys = [2.0] * 1000000
print(dot(xs, ys))
