def mask(x):
    return (x & 0xFF) + 1


def modulo(x):
    return x % 7 * 3


def floors(x):
    a = (x & 0xFF) // 3
    b = (x & 0xFF) % -3
    c = (x & 0xFF) // -4
    return a + b + c


def shifts(x, k):
    a = (x & 0xFF) << 4
    b = (x & 0xFF) >> 2
    return a + b


def wide(x):
    return (x & 0xFFFF) * (x & 0xFFFF) * 4


print(mask(300), modulo(-9), floors(1000), shifts(7, 2), wide(5))
