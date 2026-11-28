def wide(n):
    c = 0
    for i in range(0, n, 4294967296):
        c += 1
    return c


def small(n):
    c = 0
    for i in range(0, n, 4):
        c += 1
    return c


def bounded():
    c = 0
    for i in range(0, 1099511627776, 4294967296):
        c += i
    return c


print(wide(12884901888), small(10), bounded())
