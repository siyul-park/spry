def fib(n):
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)


def gcd(a, b):
    while b != 0:
        a, b = b, a % b
    return a


def sign(x):
    if x < 0:
        return -1
    elif x == 0:
        return 0
    return 1


def pick(c, a, b):
    return a if c else b


def total(n):
    s = 0
    i = 0
    while i < n:
        s += i * i
        i += 1
    return s


def spin(x):
    i = 0
    while i < 10:
        x = x * 1.5 + 1.0
        i += 1
    return x


def fact(n):
    r = 1
    while n > 1:
        r = r * n
        n -= 1
    return r


print(fib(15), gcd(48, 18), sign(-5), sign(0), sign(7), pick(True, 1, 2), pick(False, "a", "b"))
print(total(100), spin(1.0), fact(25), fact(5))
print(not True, not 0 == 1, 1 < 2 and 2 < 3, 1 > 2 or 2 > 1)
