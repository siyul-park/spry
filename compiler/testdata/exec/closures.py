def make_counter():
    count = 0

    def inc(step=1):
        nonlocal count
        count += step
        return count

    return inc


c = make_counter()
d = make_counter()
print(c(), c(), c(5), d())


def adder(n):
    return lambda x: x + n


add3 = adder(3)
print(add3(4), adder(10)(1))


def late():
    fs = []
    for i in range(3):
        fs.append(lambda: i)
    return fs


print([f() for f in late()])


def outer(a):
    def mid(b):
        def inner(c):
            return a + b + c

        return inner

    return mid


print(outer(1)(2)(3))


def fact_of(n):
    def fact(k):
        return 1 if k <= 1 else k * fact(k - 1)

    return fact(n)


print(fact_of(10), fact_of(25))


def compose(f, g):
    return lambda x: f(g(x))


def inc1(x):
    return x + 1


def sq(x):
    return x * x


h = compose(inc1, sq)
print(h(5), compose(sq, inc1)(5))


def apply_all(fs, x):
    out = []
    for f in fs:
        out.append(f(x))
    return out


print(apply_all([inc1, sq, lambda v: -v], 7))
ops = {"inc": inc1, "sq": sq}
print(ops["sq"](9), ops["inc"](9))
g = sq
print(g(6))


def mapper(f, xs):
    return [f(x) for x in xs]


print(mapper(lambda v: v * 3, [1, 2, 3]))
def shifted(k):
    return mapper(lambda v: v + k, [1, 2])


print(shifted(100))


def accumulate():
    total = 0.5
    name = "a"
    flag = False

    def step(x):
        nonlocal total, name, flag
        total += x
        name += "b"
        flag = not flag
        return total, name, flag

    step(1.0)
    return step(2.0)


print(accumulate())


def holder():
    items = [1]
    cnt = None

    def add(x):
        nonlocal cnt
        items.append(x)
        cnt = len(items)

    add(5)
    add(6)
    return items, cnt


print(holder())
print(add3 is add3, c is d)
