def small():
    total = 0
    for i in range(10):
        total += i * i
    return total


def nested():
    count = 0
    for i in range(1, 4):
        for j in range(i, 4):
            count += j - i
    return count


def triangle(n):
    count = 0
    for i in range(n):
        for j in range(i):
            count += 1
    return count


print(small(), nested(), triangle(5))
