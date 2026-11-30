def same(a, b):
    return a is b


def differ(a, b):
    return a is not b


o = [1]
print(same(o, o), same(o, [1]), same(1, 1), same("a", "a"), same(None, None))
print(differ(o, o), differ(o, [1]), differ(2, 3))
print(same(1, True), same(None, 1), same(1, None))
print(same(NotImplemented, NotImplemented))


class C:
    pass


c = C()
print(same(c, c), same(c, C()), same(c, None))
