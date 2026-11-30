def f(xs: list[str]) -> int:
    d: dict[str, str] = {}
    for x in xs:
        d[x] = x + x
    t = 0
    for x in xs:
        v = d.get(x)
        if v:
            t += len(v)
    return t
print(f(["a", "bb"]))
