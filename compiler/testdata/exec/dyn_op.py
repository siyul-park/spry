class V:
    def __init__(self, n):
        self.n = n

    def __add__(self, o):
        if isinstance(o, V):
            return V(self.n + o.n)
        if isinstance(o, int):
            return V(self.n + o)
        return NotImplemented

    def __radd__(self, o):
        print("V.__radd__")
        if isinstance(o, int):
            return V(o + self.n)
        return NotImplemented

    def __eq__(self, o):
        if isinstance(o, V):
            return self.n == o.n
        return NotImplemented

    def __lt__(self, o):
        if isinstance(o, V):
            return self.n < o.n
        return NotImplemented


class W:
    def __radd__(self, o):
        print("W.__radd__")
        return "w"


class Sub(V):
    def __radd__(self, o):
        print("Sub.__radd__")
        return V(0)


def add(a, b):
    return a + b


def sub(a, b):
    return a - b


def mul(a, b):
    return a * b


def lt(a, b):
    return a < b


def le(a, b):
    return a <= b


def eq(a, b):
    return a == b


def ne(a, b):
    return a != b


def neg(a):
    return -a


def show(x):
    if isinstance(x, V):
        print("V", x.n)
    else:
        print(x)


show(add(1, 2))
show(add(2**62, 2**62))
show(add(2**63 - 1, 1))
show(add(1, 2.5))
show(add(1.5, 2))
show(add(True, 1))
show(sub(2**63 * -1, 1))
show(mul(2**40, 2**40))
show(mul(3, 4.0))
show(add("a", "b"))
show(add([1], [2]))
show(add((1,), (2, 3)))
show(mul("ab", 2))
show(mul([1, 2], 2))
show(add(V(1), V(2)))
show(add(V(1), 5))
show(add(5, V(1)))
show(add(5, W()))
show(add(V(1), Sub(2)))
show(add(3, Sub(2)))
show(lt(1, 2.5))
show(lt("a", "b"))
show(lt([1, 2], [1, 3]))
show(lt(V(1), V(2)))
show(le(2, 2))
show(eq(1, 1.0))
show(eq(2**64, 2**64))
show(eq("a", "a"))
show(eq(V(1), V(1)))
show(eq(V(1), 3))
show(ne(V(1), V(2)))
show(ne(1, "a"))
show(neg(5))
show(neg(2.5))
show(neg(-(2**63)))


def attempt(op, a, b):
    try:
        if op == "add":
            show(add(a, b))
        elif op == "sub":
            show(sub(a, b))
        elif op == "mul":
            show(mul(a, b))
        elif op == "lt":
            show(lt(a, b))
        else:
            show(le(a, b))
    except TypeError as e:
        print(e)


attempt("add", 1, "a")
attempt("add", "a", 1)
attempt("sub", "a", "b")
attempt("mul", "a", "b")
attempt("mul", 2.5, "b")
attempt("add", None, 1)
attempt("lt", 1, "a")
attempt("lt", "a", 1)
attempt("lt", V(1), 2)
attempt("le", V(1), V(2))
attempt("lt", None, None)
attempt("add", V(1), "a")
attempt("add", W(), 1)
try:
    show(neg("a"))
except TypeError as e:
    print(e)
try:
    show(neg(None))
except TypeError as e:
    print(e)
