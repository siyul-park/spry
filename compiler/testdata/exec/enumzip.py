xs = [10, 20, 30]
ys = ["a", "b", "c", "d"]
for i, x in enumerate(xs):
    print(i, x)
for i, x in enumerate(xs, 5):
    print(i, x)
for i, x in enumerate(xs, start=-1):
    print(i, x)
for a, b in zip(xs, ys):
    print(a, b)
for a, b, c in zip(xs, ys, [1.5, 2.5, 3.5]):
    print(a, b, c)
for p in zip(xs, ys):
    print(p)
for i, c in enumerate("héy"):
    print(i, c)
for i, v in enumerate(x * 2 for x in xs):
    print(i, v)
for a, b in zip(range(3), xs):
    if a == 1:
        continue
    print(a, b)
for a, b in zip(xs, ys):
    if a == 20:
        break
else:
    print("no")
print([i * x for i, x in enumerate(xs)])
print([(a, b) for a, b in zip(xs, ys) if a > 10])
print(list(enumerate(ys)), list(zip(xs, ys)), dict(zip(ys, xs)), tuple(enumerate(xs)))
print({a: b for a, b in zip(ys, xs)})
print(sum(i for i, _ in enumerate(xs)))
