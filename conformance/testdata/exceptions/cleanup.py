class Guard:
    def __init__(self, name: str, swallow: bool):
        self.name = name
        self.swallow = swallow

    def __enter__(self) -> "Guard":
        print("enter", self.name)
        return self

    def __exit__(self, kind: object, value: object, tb: object) -> bool:
        print("exit", self.name)
        return self.swallow


def early(n: int) -> int:
    try:
        if n > 0:
            return n
        print("fell through")
    finally:
        print("finally early", n)
    return -1


def loops() -> None:
    for i in range(4):
        try:
            if i == 1:
                continue
            if i == 3:
                break
            print("body", i)
        finally:
            print("fin", i)
    print("after loop")


def nested(n: int) -> str:
    try:
        try:
            if n == 0:
                raise ValueError("v")
            if n == 1:
                raise KeyError("k")
            return "clean"
        except ValueError:
            return "inner value"
        finally:
            print("inner finally", n)
    except KeyError:
        return "outer key"
    finally:
        print("outer finally", n)


def cleanup() -> int:
    count = 0
    try:
        raise RuntimeError("boom")
    except RuntimeError:
        count += 1
    else:
        count += 100
    finally:
        count += 10
    return count


def swallowed() -> str:
    with Guard("a", True):
        raise ValueError("lost")
    return "after swallow"


def propagated() -> str:
    try:
        with Guard("b", False):
            raise ValueError("kept")
    except ValueError as e:
        return "caught " + str(e)
    return "unreachable"


def both() -> None:
    with Guard("outer", False) as g:
        with Guard("inner", True):
            print("in body", g.name)
            raise KeyError("x")
        print("after inner")


print(early(2), early(0))
loops()
for k in range(3):
    print(nested(k))
print(cleanup())
print(swallowed())
print(propagated())
both()
with Guard("plain", False):
    print("no error")
