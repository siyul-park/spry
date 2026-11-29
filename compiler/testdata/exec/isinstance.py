class Shape:
    def __init__(self, n: int) -> None:
        self.n = n

    def __eq__(self, o: object) -> bool:
        return isinstance(o, Shape) and self.n == o.n


class Square(Shape):
    pass


class Other:
    pass


class Left:
    pass


class Both(Left, Other):
    pass


def is_square(s: Shape) -> bool:
    return isinstance(s, Square)


def maybe(x: Shape | None) -> bool:
    return isinstance(x, Shape)


def pick(x: Square) -> bool:
    return isinstance(x, (Other, Square))


print(is_square(Square(1)), is_square(Shape(1)))
print(Shape(2) == Shape(2), Shape(2) == Square(2), Shape(2) == Shape(3))
print(maybe(None), maybe(Shape(1)), maybe(Square(1)))
print(isinstance(True, int))
print(pick(Square(1)), isinstance(Square(1), (Other, Square)))
b = Both()
print(isinstance(b, Left), isinstance(b, Other), isinstance(b, Both), isinstance(Left(), Other))
