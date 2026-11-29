def neg(x: int) -> int:
    return -x


def mk(iterable: list[int]) -> int:
    first = True
    for item in iterable:
        k = neg(item)
        if first:
            best = item
            kbest = k
            first = False
        elif k < kbest:
            best = item
            kbest = k
    return best


print(mk([5, 2, 8]))
print(min([5, 2, 8], key=lambda x: -x), max([5, 2, 8], key=lambda x: -x))
words = ["bb", "a", "ccc"]
print(min(words, key=lambda w: len(w)), max(words, key=lambda w: len(w)))
print(min(words[:0], key=lambda w: len(w), default="none"), max(words[:0], key=lambda w: len(w), default="none"))
