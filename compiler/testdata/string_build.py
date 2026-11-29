def build(n: int) -> int:
    s = ""
    for i in range(n):
        s += "ab"
    return len(s)


print(build(20000))
