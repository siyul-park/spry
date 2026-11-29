class AppError(Exception):
    pass


def inner(n: int) -> int:
    if n > 2:
        raise AppError("too big: " + str(n))
    return n


def middle(n: int) -> int:
    return inner(n + 1) * 2


print(middle(0))
print(middle(5))
