xs = [3, 1, 2, 5, 4]
fs = [0.5, 2.5, 1.5]
print(sum(xs), sum(fs), sum([]) if False else 0)
print(sum(x * x for x in xs), sum(x * 0.1 for x in xs))
print(sum([0.1] * 10), sum([1e100, 1.0, -1e100]), sum(fs, 10.0), sum(xs, 100))
print(sum(range(10)), sum(x for x in range(5) if x % 2 == 0), sum(y for y in (1, 2, 3)))
print(min(xs), max(xs), min(fs), max(fs), min("hello"), max("hello"))
print(min(xs, default=0), min([], default=-1), max([], default=-2), max((x for x in xs), default=9))
print(min(3, 1), max(3, 1), min(1.5, 2.5), min(4, 2, 9), max(4, 2, 9, 11))
print(min(xs, key=lambda v: -v), max(xs, key=lambda v: -v))
print(sorted(xs), sorted(fs), sorted("banana"), sorted(xs, reverse=True))
print(sorted(x for x in xs), sorted(xs, key=lambda v: -v), sorted(["bb", "a", "ccc"], key=lambda s: len(s)))
print(sorted([2, 1, 2, 1], key=lambda v: v % 2, reverse=True))
print(any(x > 4 for x in xs), any(x > 9 for x in xs), all(x > 0 for x in xs), all(x > 1 for x in xs))
print(any([]), all([]), any([0, 0]), all([1, 1]), any("a"), all(""))
print(sum({1: 2, 3: 4}), max({1: 2, 3: 4}), sorted({3, 1, 2}), sum({1, 2}))
print(min(x * 2 for x in xs), max(x for x in range(3)))
g = (x for x in xs)
print(sum(g), sum(g))
def e1():
    try:
        min([])
    except ValueError as e:
        print("VE", e)


def e2():
    try:
        max(x for x in [])
    except ValueError as e:
        print("VE", e)


def e3():
    try:
        min(xs[:0], key=lambda v: v)
    except ValueError as e:
        print("VE", e)


e1()
e2()
e3()
