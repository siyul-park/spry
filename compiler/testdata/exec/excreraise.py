def work(n: int) -> int:
    return 100 // n


def guard(n: int) -> int:
    try:
        return work(n)
    except ZeroDivisionError:
        print("logging")
        raise


print(guard(5))
print(guard(0))
