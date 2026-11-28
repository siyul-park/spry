xs = [3, 1, 2]
xs.append(5)
xs[0] = 4
print(xs, len(xs), xs[-1], xs[1:3], xs[::-1], 2 in xs)
total = 0
for x in xs:
    total += x
print(total)
a, b = xs[:2]
print(a, b, (a, b), [a] * 2)
words = "the quick brown fox".split()
print(words, len(words), "-".join(words))
fl = [0.5, 1.5]
s = 0.0
for f in fl:
    s += f
print(s, fl)
for c in "hé":
    print(c)
