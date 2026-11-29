def count(ws: list[str]) -> dict[str, int]:
    d: dict[str, int] = {}
    for w in ws:
        if w in d:
            d[w] += 1
        else:
            d[w] = 1
    return d


words = ["a", "b", "c", "a", "b", "a"] * 200000
d = count(words)
print(d["a"], d["b"], d["c"], len(d))
