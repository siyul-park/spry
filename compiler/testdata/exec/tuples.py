t = (1, "a", 2.5)
print(t, t[0], t[1], t[2], len(t), t == (1, "a", 2.5), t == (2, "a", 2.5))
a, b, c = t
print(a, b, c)
x, y = [7, 8]
print(x, y)
p, q = "hi", [1]
print(p, q)
one = (5,)
print(one, (), ((1, 2), [3]), (None, True))
nested = ((1, 2), (3, 4))
print(nested[1][0], nested)
vs = tuple([1, 2, 3])
print(vs, vs[0], vs[-1], len(vs), vs[1:], 2 in vs)
for e in vs:
    print(e)
print(str((1, "x")), repr(("a", [1.5, "b"])))
