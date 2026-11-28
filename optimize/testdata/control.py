def early(n):
    for i in range(n):
        if i * i > 50:
            break
    return i


def skip(n):
    total = 0
    for i in range(n):
        if i % 2 == 0:
            continue
        total += i
    return total


def guarded(x):
    if x >= 0:
        if x < 100:
            return x * 2
    return -1


def attempt(n):
    total = 0
    for i in range(n):
        try:
            total += 10 // (i - 3)
        except ZeroDivisionError:
            total -= 1
    return total


print(early(100), skip(10), guarded(5), attempt(6))
