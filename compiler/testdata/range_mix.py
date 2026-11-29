def total() -> int:
    s = 0
    for i in range(2000000):
        s += i * 3 + i // 7
    return s


print(total())
