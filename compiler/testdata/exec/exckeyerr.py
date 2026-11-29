d = {"a": 1}


def get(k: str) -> int:
    return d[k]


print(get("a"))
print(get("q"))
