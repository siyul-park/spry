def count(words: list[str]) -> dict[str, int]:
    counts: dict[str, int] = {}
    for w in words:
        if w in counts:
            counts[w] += 1
        else:
            counts[w] = 1
    return counts


def total(d: dict[str, int]) -> int:
    t = 0
    for k, v in d.items():
        t += v
    return t


print(total(count(["a", "b", "a"])))
