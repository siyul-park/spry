def gen(n):
    for i in range(n):
        yield i * 2

print(list(range(3)), tuple(range(2)), set(range(3)), list(gen(3)), tuple(gen(2)), sorted(gen(4), reverse=True))
print(list(x for x in range(3)), set(x % 2 for x in range(5)))
print(sum(gen(4)), min(gen(4)), max(gen(4)), any(gen(3)), all(gen(3)))
print(dict((i, i * i) for i in range(3)))
