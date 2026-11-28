def indexed(n):
    total = 0
    for i in range(n):
        a = i * 2 + 1
        total += a
    return total


def backwards(n):
    last = 0
    for i in range(n, 0, -1):
        last = i
    return last


def strided(lo, n):
    count = 0
    for i in range(0, n, 4):
        count += i
    return count


print(indexed(10), backwards(5), strided(0, 20))
