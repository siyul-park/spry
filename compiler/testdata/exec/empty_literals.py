print(sum([[1], [2]], []), sum([[1, 2], [3]], [0]), sum([], 5))
for x in []:
    print(x)
for i, x in enumerate([], -3):
    print(i, x)
for a, b in zip([], [1]):
    print(a, b)
print(*[], sep="x")
print([x for x in []], list(enumerate([])), sorted([]), any([]), all([]))


def smallest():
    try:
        print(min([]))
    except ValueError as e:
        print("min", e)


def largest():
    try:
        print(max([]))
    except ValueError as e:
        print("max", e)


smallest()
largest()
