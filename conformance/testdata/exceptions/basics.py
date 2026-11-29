class AppError(Exception):
    pass


class CodeError(Exception):
    def __init__(self, msg: str, code: int):
        super().__init__(msg)
        self.code = code


class Plain(Exception):
    def __init__(self, a: int, b: int):
        self.total = a + b


def risky(n: int) -> int:
    if n == 0:
        raise ValueError("zero")
    if n == 1:
        raise AppError("one", 1)
    if n == 2:
        raise CodeError("two", 2)
    if n == 3:
        raise Plain(1, 2)
    if n == 4:
        raise KeyError("k")
    return n


def attempt(n: int) -> str:
    try:
        v = risky(n)
    except ValueError as e:
        return "value " + str(e)
    except (AppError, KeyError) as e:
        return "app/key " + repr(e)
    except CodeError as e:
        return "code " + str(e.code) + " " + str(e.args)
    except Exception as e:
        return "other " + str(e.args) + " " + str(len(e.args))
    else:
        return "ok " + str(v)
    finally:
        print("done", n)


for i in range(6):
    print(attempt(i))

e1 = ValueError("a", 2)
print(e1.args, str(e1), repr(e1))
e2 = ValueError()
print(e2.args, repr(e2), str(e2) == "")
e3 = KeyError("x")
print(str(e3), repr(e3))
e4 = KeyError(3)
print(str(e4), e4.args)
s = SystemExit(3)
print(s.code, SystemExit().code, len(SystemExit(1, 2).args))
print(StopIteration().value, StopIteration(5).value)
print(AppError("m").args, str(AppError()), repr(AppError("m", 1)))
c = CodeError("hi", 9)
print(c.args, c.code, str(c), repr(c))
print(Plain(2, 3).args, Plain(2, 3).total)

try:
    try:
        raise ValueError("inner")
    except ValueError as e:
        raise RuntimeError("outer") from e
except RuntimeError as r:
    print(repr(r), repr(r.__cause__), r.__context__ is r.__cause__, r.__suppress_context__)

try:
    try:
        raise ValueError("first")
    except ValueError:
        raise KeyError("second")
except KeyError as k:
    print(repr(k.__context__), k.__cause__, k.__suppress_context__)

try:
    try:
        raise ValueError("again")
    except ValueError:
        raise
except ValueError as v:
    print("reraised", v)

try:
    raise ValueError("a") from None
except ValueError as v:
    print(v.__cause__, v.__suppress_context__)
