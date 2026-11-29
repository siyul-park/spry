def find(d: dict[int, int], k: int) -> int:
    v = d.get(k)
    if v is None:
        return -1
    return v


def count(d: dict[int, int], keys: list[int]) -> int:
    n = 0
    for k in keys:
        if d.get(k) is not None:
            n += 1
    return n


def flipped(d: dict[int, int], k: int) -> bool:
    return None is d.get(k)


def zero(d: dict[int, int], k: int) -> bool:
    return d.get(k) is not None


d = {1: 10, 2: 0, 3: 30}
print(find(d, 1), find(d, 2), find(d, 9))
print(count(d, [1, 2, 3, 4, 5]))
print(flipped(d, 2), flipped(d, 7))
print(zero(d, 2), zero(d, 7))
