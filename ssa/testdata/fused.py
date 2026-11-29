def indexed(xs):
    total = 0
    for i, x in enumerate(xs, 1):
        total += i * x
    return total


def pairs(xs, ys):
    return [a + b for a, b in zip(xs, ys) if a > 0], dict(zip(xs, ys))


def show(xs, sep):
    print(*xs, sep=sep)


print(indexed([1, 2]), pairs([1], [2]))
show([1, 2], "-")
