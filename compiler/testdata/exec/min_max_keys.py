xs = [3, 1, 2, 5, 4]
nan = float("nan")
order = []
def k(v):
    order.append(v)
    return -v
print(min(10, 20, key=k), max(10, 20, key=k), order)
order2 = []
def k2(v):
    order2.append(v)
    return v % 3
print(min(xs, key=k2), max(xs, key=k2), order2)
print(min(5, 3, 9, key=k), max(5, 3, 9, key=k))
print(min(xs, key=lambda v: -v, default=0), min(xs[:0], key=lambda v: -v, default=7), max(xs[:0], key=lambda v: v, default=8))
print(min(nan, 1.0), min(1.0, nan), max(nan, 1.0), max(1.0, nan), min([nan, 1.0]), min([1.0, nan]), max([nan, 1.0]), max([1.0, nan]))
def e1():
    try:
        sum(["a"], "")
    except TypeError as e:
        print(e)
    try:
        min(xs[:0], key=lambda v: v)
    except ValueError as e:
        print(e)
e1()
