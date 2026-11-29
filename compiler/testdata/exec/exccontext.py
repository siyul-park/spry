def convert(text: str) -> int:
    try:
        return int(text)
    except ValueError:
        raise RuntimeError("cannot convert")


print(convert("12"))
print(convert("zz"))
