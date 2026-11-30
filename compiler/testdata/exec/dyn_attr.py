class A:
    def __init__(self, x):
        self.x = x

    def hello(self):
        return "A" + str(self.x)


class B:
    def __init__(self, x, y):
        self.x = x
        self.y = y

    def hello(self):
        return "B" + str(self.y)


def read_x(o):
    return o.x


def write_x(o, v):
    o.x = v


def hello(o):
    return o.hello()


def read_y(o):
    return o.y


a, b = A(1), B(2, 3)
print(read_x(a), read_x(b))
write_x(a, 10)
write_x(b, 20)
print(read_x(a), read_x(b))
print(hello(a), hello(b))
m = a.hello
print(m())
print(read_y(b))
for f in (lambda: read_y(a), lambda: read_x(5), lambda: hello("s"), lambda: read_x(None)):
    try:
        f()
    except AttributeError as e:
        print(e)
try:
    write_x(7, 1)
except AttributeError as e:
    print(e)
