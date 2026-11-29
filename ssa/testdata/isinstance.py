class Shape:
    def __init__(self, n: int):
        self.n = n


class Square(Shape):
    pass


class Unit(Square):
    pass


class Other:
    def __init__(self, n: int):
        self.n = n


class Mixin:
    pass


class Left(Mixin):
    pass


class Both(Left, Other):
    pass


class V:
    def __init__(self, n: int):
        self.n = n

    def __eq__(self, o: object) -> bool:
        return isinstance(o, V) and o.n == self.n


def sub(s: Shape) -> bool:
    return isinstance(s, Square)


def exact(s: Square) -> bool:
    return isinstance(s, Shape) and isinstance(s, Square) and isinstance(s, object)


def unrelated(s: Square) -> bool:
    return isinstance(s, Other)


def mixed(m: Mixin) -> bool:
    return isinstance(m, Other)


def obj(o: object) -> bool:
    return isinstance(o, Shape)


def any_obj(o: object) -> bool:
    return isinstance(o, object)


def nullable(s: Shape | None) -> bool:
    return isinstance(s, Shape)


def nullable_object(s: Shape | None) -> bool:
    return isinstance(s, object)


def booleans(b: bool, i: int) -> bool:
    return isinstance(b, int) and isinstance(i, bool) and isinstance(i, int)


def builtins(i: int, s: str) -> bool:
    return isinstance(i, str) or isinstance(s, int) or isinstance(i, float)


def pair(s: Shape) -> bool:
    return isinstance(s, (Other, Square))


def pair_true(s: Square) -> bool:
    return isinstance(s, (Other, Shape))


def pair_false(s: Square) -> bool:
    return isinstance(s, (Other, int))


def union(o: int | str) -> bool:
    return isinstance(o, (int, bytes))


print(
    sub(Square(1)), exact(Unit(1)), unrelated(Unit(1)), mixed(Both(1)), obj(Square(1)), any_obj(V(1)),
    nullable(None), nullable_object(None), booleans(True, 1), builtins(1, "a"),
    pair(Square(1)), pair_true(Square(1)), pair_false(Square(1)), union(1), V(1) == V(1), V(1) == 1,
)
