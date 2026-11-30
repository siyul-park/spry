class P:
    pass
def f(x):
    return x
a = f(1) if len("a") else f("s")
b = [P(), P()]
print(b[0] is b[1], b[0] is b[0])
