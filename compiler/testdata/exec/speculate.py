def total(n):
    s = 0
    for i in range(n):
        s += i
    return s


def accumulate(s, n):
    for i in range(n):
        s += i
    return s


def shrink(s, n):
    for i in range(n):
        s -= i * 1000000007
    return s


def triple(x, n):
    for i in range(n):
        x = x * 3 - i
    return x


def flip(s, n):
    for i in range(n):
        s = -s - i
    return s


def counted(s, n):
    i = 0
    while i < n:
        s += i * i
        i += 1
    return s


def branchy(s, n):
    for i in range(n):
        if i % 3 == 0:
            s += i * 4611686018427387904
        else:
            s -= 1
    return s


def early(s, n):
    i = 0
    for i in range(n):
        s += i * 1000000007
        if s > 5000000000:
            break
    return s + i


def nested(s, n, m):
    for i in range(n):
        for j in range(m):
            s += i * j * 4611686018427387904
    return s


big = 2**63
print(total(1000), total(0), total(100000))
print(accumulate(0, 10), accumulate(big - 5, 10), accumulate(big - 1, 1), accumulate(big - 1, 2))
print(accumulate(2**64, 5), accumulate(-(2**65), 5), accumulate(2**100 + 7, 0))
print(shrink(0, 10), shrink(-big + 100, 5), shrink(-big, 1), shrink(2**64, 3))
print(triple(1, 10), triple(2**61, 3), triple(2**62, 1), triple(2**62, 2), triple(3**39, 2), triple(-(2**62), 3))
print(flip(1, 5), flip(big - 1, 3), flip(-big, 2), flip(2**70, 2))
print(counted(0, 10), counted(big - 100, 10), counted(-big, 4), counted(2**64, 3))
print(branchy(0, 10), branchy(1, 3), branchy(-big, 9), branchy(big - 1, 4))
print(early(0, 10), early(big - 3, 10), early(-big, 4), early(2**64, 3))
print(nested(0, 3, 3), nested(0, 4, 4), nested(big - 1, 3, 3), nested(-(2**70), 2, 5))
