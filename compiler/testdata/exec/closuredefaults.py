# Each def or lambda that runs makes a function object with its own defaults
# (CPython 3.14 prints [0, 10, 20], then the lines of make and the counters).
fs = [lambda i=i: i * 10 for i in range(3)]
print([f() for f in fs])


def make(n):
    out = []
    for i in range(n):

        def g(x, k=i * 2, s=str(i)):
            return s + ":" + str(x + k)

        out.append(g)
    return out


for f in make(3):
    print(f(1), f(1, 10), f(1, s="z"))


def outer(a):
    def inner(b=a + 1):
        return b * 2

    return inner() + inner(5)


print(outer(1), outer(10))
