def doubling(n):
    i = 1
    while i < n:
        i = i * 2
    return i


def counter(n):
    i = 0
    while i < n:
        i += 1
    return i


def limited():
    i = 0
    while i < 100:
        i += 3
    return i


def negate(x):
    return -x


def division(a, b):
    return a // b + a % b


print(doubling(100), counter(5), limited(), negate(3), division(7, 2))
