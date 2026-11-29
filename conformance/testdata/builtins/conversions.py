big = 10**30
print(int("ff", 16), int("0xff", 16), int("0xff", 0), int(" -101 ", 2), int("z", 36), int("1_000", 10), int("0b11", 0))
print(int(2.9), int(-2.9), int(True), int("42"), int(big), int(-big))
print(float("1.5"), float(" 2e3 "), float("inf"), float("-INF"), float("nan"), float("1_0.5"), float(True), float(7), float(big))
print(abs(-5), abs(5), abs(0), abs(-big), abs(-2.5), abs(True), abs(-2 ** 63), abs(-(2 ** 62)))
print(float("-nan"), float("1e999"), float(".5"), float("5."))
def show(msg):
    print(msg)


def a1(s):
    try:
        print(int(s, 16))
    except ValueError as e:
        show(e)


def a2(s):
    try:
        print(int(s, 1))
    except ValueError as e:
        show(e)


def a3(s):
    try:
        print(float(s))
    except ValueError as e:
        show(e)


def a4(s):
    try:
        print(int(s))
    except ValueError as e:
        show(e)


a1("xyz")
a1("")
a2("1")
a3("abc")
a3("0x1p3")
a3("1__0")
a4("1.5")
