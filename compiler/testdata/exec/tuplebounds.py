def f(t: tuple[int, ...], i: int) -> int:
    return t[i]

print(f((1, 2), -1))
print(f((1, 2), 2))
