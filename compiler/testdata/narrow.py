def count():
    s = 0
    for i in range(10):
        s += i
    return s


def last():
    x = 0
    for i in range(10):
        x = i * i + 3
    return x


def index(n):
    s = 0
    for i in range(n):
        s += i
    return s


def arith():
    t = 0
    for i in range(-8, 9):
        t += i // 3 + i % 4 + (i << 2) + (i & 6) - (-i) + ~i
    return t


print(count(), last(), index(5), arith())
