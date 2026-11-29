def totals(xs, fs):
    return sum(xs), sum(fs), sum(x for x in fs), sum(xs, 0.5)


def extremes(xs):
    return min(xs), max(xs, default=0), min(xs, key=lambda x: -x), max(xs, 3), min(1, 2, 3)


def predicates(xs):
    return any(x > 0 for x in xs), all(xs), sorted(xs, reverse=True), sorted(xs, key=lambda x: -x)


print(totals([1, 2], [0.5]), extremes([1, 2]), predicates([1, 2]))
