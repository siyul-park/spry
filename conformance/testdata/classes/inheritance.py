class Shape:
    sides = 0

    def __init__(self, name: str) -> None:
        self.name = name

    def area(self) -> int:
        return 0

    def describe(self) -> str:
        return self.name + " with area " + str(self.area())


class Square(Shape):
    sides = 4

    def __init__(self, side: int) -> None:
        super().__init__("square")
        self.side = side

    def area(self) -> int:
        return self.side * self.side


class Rect(Shape):
    def __init__(self, w: int, h: int) -> None:
        super().__init__("rect")
        self.w = w
        self.h = h

    def area(self) -> int:
        return self.w * self.h

    def grow(self, d: int) -> None:
        self.w += d
        self.h += d


class Cube(Square):
    def area(self) -> int:
        return 6 * self.side * self.side


def total(shapes: list[Shape]) -> int:
    t = 0
    for s in shapes:
        t += s.area()
    return t


shapes = [Square(2), Rect(2, 5), Shape("blob"), Cube(3)]
print(total(shapes))
for s in shapes:
    print(s.describe())

r = Rect(1, 2)
r.grow(3)
print(r.w, r.h, r.area())
print(Shape.sides, Square.sides, Cube.sides)



def kind(o: Shape | int | str | None) -> str:
    if isinstance(o, Cube):
        return "cube"
    if isinstance(o, Square):
        return "square"
    if isinstance(o, Rect):
        return "rect"
    if isinstance(o, Shape):
        return "shape"
    return "other"


for s in shapes:
    print(kind(s))
print(kind(3), kind("x"), kind(None))
print(isinstance(shapes[0], Shape), isinstance(Cube(1), Square))
