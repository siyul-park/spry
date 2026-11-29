class AppError(Exception):
    pass


def plain(a: int, b: int) -> int:
    return a + b


def guarded(xs: list[int], i: int) -> int:
    try:
        return xs[i] + 1
    except IndexError:
        return -1
    except AppError as e:
        raise ValueError("app") from e


def fail(n: int) -> int:
    if n > 2:
        raise AppError("big")
    return n


def cleanup(n: int) -> int:
    try:
        return fail(n)
    finally:
        print("done")


print(plain(1, 2), guarded([1, 2], 5), cleanup(1))
