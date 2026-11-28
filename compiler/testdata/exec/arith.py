def add(a, b):
    return a + b


def sub(a, b):
    return a - b


def mul(a, b):
    return a * b


def neg(a):
    return -a


big = 2**62
print(add(1, 2), sub(1, 2), mul(3, 4), neg(5), neg(-5))
print(add(big, big), add(2**63 - 1, 1), sub(-(2**63), 1), mul(2**32, 2**32), mul(-(2**63), -1))
print(add(2**64, 1), sub(2**64, 2**64), mul(2**64, 0), neg(-(2**63)), neg(2**64))
print(add(big, big) == 2**63, add(1, 1) == 2, add(1, 1) != 2, 1 < 2, 2**64 > 2**63, 3 <= 3, 4 >= 5)
