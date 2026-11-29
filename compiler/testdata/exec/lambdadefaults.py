fs2 = []
for j in range(3):
    fs2.append(lambda y=j + 100, z=[j]: y + len(z))
print([h() for h in fs2], fs2[0](1))


def counter():
    def step(by: int = 1, acc: list[int] = [0]) -> int:
        acc[0] += by
        return acc[0]

    return step


c = counter()
print(c(), c(), c(5))
