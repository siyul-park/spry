def add(a: int, b: int) -> int:
    return a + b


def fib(n: int) -> int:
    if n < 2:
        return n
    return fib(n - 1) + fib(n - 2)


def scale(value: int, times: int = 2) -> int:
    return value * times


print(add(2, 3), fib(15))
print(scale(4), scale(5, times=3))
