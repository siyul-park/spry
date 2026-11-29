# CPython 3.14: type(None) is NoneType, so isinstance(s, type(None)) is True for
# None and False for a Shape.
class Shape:
    pass


def is_none(s: Shape | None) -> bool:
    return isinstance(s, type(None))


print(is_none(None), is_none(Shape()))
