class P:
    def __init__(self, n: int) -> None:
        self.n = n
def same(a: P, b: P) -> bool:
    return a == b
p = P(1)
print(same(p, p), same(p, P(1)))
