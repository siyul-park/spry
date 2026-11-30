def call(f, x):
    return f(a=x)
def g(a):
    return a + 1
print(call(g, 1))
