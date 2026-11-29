def range_sum():
    s = 0
    for i in range(2000000):
        s += i
    return s


def range_mix():
    s = 0
    for i in range(2000000):
        s += i * 3 + i // 7
    return s


def while_acc(s, n):
    i = 0
    while i < n:
        s += i * i
        i += 1
    return s


def param_acc(s, n):
    for i in range(n):
        s += i
    return s


def grow(x, n):
    for i in range(n):
        x = x * 3 - i
    return x


def branchy(s, n):
    for i in range(n):
        if i % 3 == 0:
            s += i
        else:
            s -= 1
    return s


def early(s, n):
    for i in range(n):
        s += i * 1000000007
        if s > 5000000000:
            break
    return s + i


def nested(s, n, m):
    for i in range(n):
        for j in range(m):
            s += i * j
    return s


def negate(s, n):
    for i in range(n):
        s = -s + i
    return s


def list_sum(xs):
    s = 0
    for x in xs:
        s += x
    return s


def halve(x, n):
    for i in range(n):
        x = x // 2 + i
    return x


print(range_sum(), range_mix(), while_acc(0, 5), param_acc(0, 5), grow(1, 5), branchy(0, 5))
print(early(0, 5), nested(0, 3, 3), negate(1, 5), list_sum([1, 2, 3]), halve(100, 5))
