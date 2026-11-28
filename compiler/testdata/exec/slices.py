xs = [1, 2, 3, 4, 5]
fs = [0.5, 1.5, 2.5]
t = tuple(xs)
n = 0
for i in range(-7, 8):
    for j in range(-7, 8):
        for k in (-3, -2, -1, 1, 2, 3):
            a = xs[i:j:k]
            b = "héllo"[i:j:k]
            c = fs[i:j:k]
            d = t[i:j:k]
            n += len(a) + len(b) + len(c) + len(d)
print(n)
print(xs[2:], xs[:-1], xs[-2:], xs[:], "héllo"[1:], "héllo"[:-2], fs[1:], t[::-1])
for i in range(-5, 5):
    print(i, xs[i % 5], xs[i - 5 if i >= 0 else i])
