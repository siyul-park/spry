def find(xs: list[str], k: str) -> str | None:
    for x in xs:
        if x == k:
            return x
    return None
r = find(["a", "b"], "b")
if r is not None:
    print(r.upper())
print(find(["a"], "z"))
x: str | None = "a"
y: str | None = None
print(x, y, f"{x}-{y}", str(y), str(x))
