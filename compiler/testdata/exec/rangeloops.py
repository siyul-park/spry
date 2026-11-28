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
    i = -1
    for i in range(n):
        pass
    return i


print(stop_only(5), start_stop(2, 6), const_step(0, 9), down(0, 4))
print(leave(5), leave(10), nested(5), after(4), after(0))
print(stop_only(0), stop_only(-3), start_stop(5, 2), down(5, 0))
