class Shape:
    def __init__(self, n: int) -> None:
        self.n = n

    def area(self) -> int:
        return 0


class Square(Shape):
    def area(self) -> int:
        return self.n * self.n


class Rect(Shape):
    def area(self) -> int:
        return self.n * 2


class Leaf(Rect):
    pass


def virtual(s: Shape) -> int:
    return s.area()


def exact(s: Leaf) -> int:
    return s.area()


def fresh() -> int:
    s: Shape = Square(3)
    return s.area()


def kind(o: Shape | int) -> bool:
    return isinstance(o, Rect)


print(virtual(Square(2)) + exact(Leaf(4)) + fresh())
print(kind(Leaf(1)), kind(Square(1)), kind(5))
