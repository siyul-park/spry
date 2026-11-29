def make_counter():
    count = 0

    def inc(step: int = 1) -> int:
        nonlocal count
        count += step
        return count

    return inc


def apply(f, x: int) -> int:
    return f(x)


def twice() -> int:
    def double(n: int) -> int:
        return n * 2

    return double(double(3))


def scaled(k: int) -> int:
    def mul(n: int) -> int:
        return n * k

    return apply(mul, 5)


c = make_counter()
print(c(), c(), c(5), twice(), scaled(4))
