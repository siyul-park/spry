def idx(xs: list[int], i: int) -> int:
    return xs[i]


def div(a: int, b: int) -> int:
    return a // b


def look(d: dict[str, int], k: str) -> int:
    return d[k]


def rng(step: int) -> int:
    total = 0
    for i in range(0, 10, step):
        total += i
    return total


def none_attr(o: "Box | None") -> int:
    return o.v


class Box:
    def __init__(self, v: int):
        self.v = v


def deep(n: int) -> int:
    return deep(n + 1) + 1


print("same function")
xs = [1, 2, 3]
try:
    print(xs[7])
except IndexError as e:
    print("IndexError", e)
try:
    print(10 // (len(xs) - 3))
except ZeroDivisionError as e:
    print("ZeroDivisionError", e)
try:
    print(10 % (len(xs) - 3))
except ZeroDivisionError as e:
    print("ZeroDivisionError", e)
d = {"a": 1}
try:
    print(d["b"])
except KeyError as ke:
    print("KeyError", ke, ke.args)

print("outer function")
for fn in range(5):
    try:
        if fn == 0:
            print(idx(xs, 9))
        elif fn == 1:
            print(div(1, fn - 1))
        elif fn == 2:
            print(look(d, "zz"))
        elif fn == 3:
            print(rng(0))
        else:
            print(none_attr(None))
    except (IndexError, ZeroDivisionError) as e:
        print("arith/index", repr(e))
    except KeyError as e:
        print("key", repr(e))
    except ValueError as e:
        print("value", e)
    except AttributeError as e:
        print("attr", e)

print("host")
try:
    print(int("x1"))
except ValueError as e:
    print(e)
big = 10**30
try:
    print(big // (big - big))
except ZeroDivisionError as e:
    print("bigint", e)

print("recursion")
try:
    deep(0)
except RecursionError as e:
    print("recursion", repr(e)[:20])

print("order")
try:
    try:
        print(xs[5])
    finally:
        print("cleanup")
except IndexError:
    print("caught after finally")

print("range value")


def consume(r: range) -> int:
    t = 0
    for x in r:
        t += x
    return t


def make(step: int) -> int:
    return consume(range(0, 10, step))


print(make(3))
try:
    print(make(0))
except ValueError as err:
    print("value", err)
