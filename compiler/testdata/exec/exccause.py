def load(key: str) -> int:
    d = {"a": 1}
    try:
        return d[key]
    except KeyError as e:
        raise ValueError("bad key " + key) from e


print(load("a"))
print(load("b"))
