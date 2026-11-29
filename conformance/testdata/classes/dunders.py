class V:
    def __init__(self, x: int) -> None:
        self.x = x

    def __add__(self, o: "V") -> "V":
        return V(self.x + o.x)

    def __eq__(self, o: "V | int") -> bool:
        return isinstance(o, V) and self.x == o.x

    def __lt__(self, o: "V") -> bool:
        return self.x < o.x

    def __len__(self) -> int:
        return self.x

    def __str__(self) -> str:
        return "V<" + str(self.x) + ">"

    def __repr__(self) -> str:
        return "V(" + str(self.x) + ")"


a = V(1)
b = V(2)
c = a + b
print(c, a == b, a != b, a < b, b < a, len(c))
print(repr(c), str(c), f"{c}")
print(a == V(1), a is b, a is not b)
