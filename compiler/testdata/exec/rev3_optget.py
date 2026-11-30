def sget(d: dict[int, str], k: int) -> str:
    v = d.get(k)
    if v is not None:
        return v + "!"
    return ""
print(sget({1: "x"}, 1), sget({1: "x"}, 2))
