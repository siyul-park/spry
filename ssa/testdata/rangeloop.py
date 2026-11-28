def stop_only(n):
    total = 0
    for i in range(n):
        total += i
    return total


def start_stop(a, b):
    total = 0
    for i in range(a, b):
        total += i
    return total


def const_step(a, b):
    total = 0
    for i in range(a, b, 2):
        total += i
    return total


def down(a, b):
    total = 0
    for i in range(b, a, -1):
        total += i
    return total


def var_step(a, b, s):
    total = 0
    for i in range(a, b, s):
        total += i
    return total


def zero_step(n):
    for i in range(0, n, 0):
        print(i)
    return 1


def leave(n):
    for i in range(n):
        if i == 3:
            continue
        if i == 7:
            break
        print(i)
    else:
        return -1
    return i


def nested(n):
    count = 0
    for i in range(1, n):
        for j in range(i, n, 2):
            count += i * j
    return count


def after(n):
    for i in range(n):
        pass
    return i


def shadowed(n):
    def range(k):
        return [k, k + 1]

    total = 0
    for i in range(n):
        total += i
    return total


def comp(n):
    return [i * i for i in range(n) if i % 2 == 0]


def tuple_target(n):
    pairs = [(0, 0)]
    for pairs[0] in [(1, 2)]:
        pass
    for x in range(n):
        pairs.append((x, x))
    return pairs


print(stop_only(5), start_stop(2, 6), const_step(0, 9), down(0, 4), var_step(0, 10, 3), var_step(9, 0, -4))
print(leave(5), leave(10), nested(5), after(4), shadowed(3), comp(7), tuple_target(2))
try:
    zero_step(3)
except ValueError as e:
    print(e)
