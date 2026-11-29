import math


def hypot(a, b):
    return math.sqrt(a * a + b * b)


def energy(xs):
    return sum(x * x for x in xs)


def collect(xs):
    out = []
    for x in xs:
        out.append(x)
    return out


def lowest(xs):
    return min(xs)


def whole(x):
    return math.floor(x) + abs(math.ceil(x))


print(hypot(3.0, 4.0), energy([1.0, 2.0, 3.0]), collect([1, 2]), lowest([3, 1, 2]), whole(2.5))
