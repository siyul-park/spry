from typing import Generator


class BaseProblem(Exception):
    pass


class Specific(BaseProblem):
    def __init__(self, what: str):
        super().__init__("specific: " + what)
        self.what = what


class Loud(Exception):
    def __str__(self) -> str:
        return "LOUD"


def pick(n: int) -> None:
    if n == 0:
        raise Specific("zero")
    if n == 1:
        raise BaseProblem("base")
    if n == 2:
        raise Loud()


for n in range(4):
    try:
        pick(n)
        print("no error", n)
    except Specific as s:
        print("specific", s.what, s.args)
    except BaseProblem as b:
        print("base", b)
    except Loud as loud:
        print("loud", loud)


def retry(limit: int) -> int:
    attempts = 0
    while True:
        attempts += 1
        try:
            if attempts < limit:
                raise RuntimeError("again " + str(attempts))
            return attempts
        except RuntimeError as r:
            print("retry", r)
            continue


print(retry(3))


def stream(n: int) -> Generator[int, None, None]:
    for i in range(n):
        try:
            if i == 1:
                raise ValueError("skip")
            yield i
        except ValueError:
            yield -1


print([x for x in stream(3)])


def nested(a: int, b: int) -> str:
    try:
        try:
            return str(a // b)
        except ZeroDivisionError:
            raise ValueError("wrapped")
    except ValueError as v:
        return "outer " + str(v) + " " + repr(v.__context__)


print(nested(4, 2), nested(1, 0))
assert nested(1, 1) == "1"
try:
    assert nested(1, 1) == "2", "mismatch"
except AssertionError as ae:
    print("assertion", ae)
