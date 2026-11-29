# CPython 3.14: isinstance(s, type(None)) is True for None and False for a
# Shape; the same holds for a tuple of classes that names type(None).
class Shape:
    pass


def is_none(s: Shape | None) -> bool:
    return isinstance(s, type(None))


def not_shape(s: Shape | None) -> bool:
    return isinstance(s, (Shape, type(None)))


def never(s: Shape) -> bool:
    return isinstance(s, type(None))


print(is_none(None), is_none(Shape()), not_shape(None), never(Shape()))
