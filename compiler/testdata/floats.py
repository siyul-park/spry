def poly(x, y):
    return x * y - x / y + 1.5


def spin(x):
    i = 0
    while i < 3:
        x = x * 1.5
        i += 1
    return x


print(poly(2.0, 4.0), spin(1.0))
