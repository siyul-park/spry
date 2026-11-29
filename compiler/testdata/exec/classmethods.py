class C:
    k = 5

    def __init__(self, v: int) -> None:
        self.v = v

    @classmethod
    def make(cls, v: int) -> "C":
        return cls(v)

    @classmethod
    def twice(cls) -> int:
        return cls.k * 2

    @staticmethod
    def helper(a: int) -> int:
        return a + 1

x = C.make(3)
print(x.v, C.twice(), C.helper(1), x.twice())
