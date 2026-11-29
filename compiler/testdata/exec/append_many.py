def fill(n):
    xs = []
    for i in range(n):
        xs.append(i)
    return xs


def collect(n):
    xs = []
    i = 0
    while i < n:
        xs.append(i * 2)
        i += 1
    return xs


a = fill(300000)
b = collect(300000)
print(len(a), a[-1], len(b), b[-1], sum(a) + sum(b))
