def sh(a, b):
    return a << b


def rs(a, b):
    return a >> b


def band(a, b):
    return a & b


def bor(a, b):
    return a | b


def bxor(a, b):
    return a ^ b


def inv(a):
    return ~a


def td(a, b):
    return a / b


def half(a):
    return a + 0.5


def cube(a):
    return a**3


print(sh(1, 62), sh(1, 63), sh(1, 64), sh(-1, 63), sh(3, 62), sh(0, 100), sh(5, 0), sh(2**64, 2))
print(rs(-8, 1), rs(8, 70), rs(-8, 70), rs(2**70, 3), rs(5, 0), rs(-1, 63))
print(band(12, 10), bor(12, 10), bxor(12, 10), inv(5), inv(2**64), band(2**64 + 5, 7), bor(2**63, 1))
print(td(1, 3), td(2**60, 3), td(2**70, 2**68), td(-7, 2), td(10**18, 3), td(2**53 + 1, 1))
print(half(3), half(2**64), half(2**53 + 1), half(-2))
print(cube(2), cube(-2), cube(2**30), cube(0))
print(5 << 2, 5 >> 1, 2**100 >> 90, 6 & 3, 6 | 3, 6 ^ 3, ~0)
