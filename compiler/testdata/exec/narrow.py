def floors():
    for i in range(-7, 8):
        print(i // 3, i % 3, i // -3, i % -3, (i - 20) // 4, (i - 20) % 4)


def divisors():
    for d in range(-3, 4):
        if d == 0:
            continue
        print(7 // d, -7 // d, 7 % d, -7 % d)


def shifts():
    for i in range(0, 20):
        print(i << 3, i >> 2, (i << i) & 255, (i * 1000) >> i, (-i * 77) >> 3)


def bits():
    for i in range(-4, 5):
        print(~i, -i, i & 6, i | 1, i ^ 5)


def large_step():
    s = 0
    for i in range(0, 1000000, 250000):
        s += i
    print(s)
    for i in range(10, -1, -3):
        print(i)
    for i in range(0, 1099511627776, 274877906944):
        print(i)


def big_stop():
    i = -1
    for i in range(2**70):
        if i == 5:
            print("break", i)
            break
    for i in range(0, 2**70, 3):
        if i > 10:
            break
        print(i)
    for i in range(10, -(2**70), -4):
        if i < -10:
            break
    print(i)
    for i in range(-(2**70)):
        print("never")
    print(i)


def clamped(n):
    i = -1
    for i in range(n):
        if i == 3:
            break
    return i


def mixed(n):
    total = 0
    for i in range(n):
        total += i * 3 + i // 7 - (i % 5)
    return total


def compare(n):
    count = 0
    for i in range(n):
        if i < 3 or i >= 7 and i != 9:
            count += 1
    return count


floors()
divisors()
shifts()
bits()
large_step()
big_stop()
print(clamped(2**70), clamped(2**62 + 5), clamped(10))
print(mixed(100), mixed(0), compare(12), compare(0))
