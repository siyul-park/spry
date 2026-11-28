xs = [10, 20, 30, 40]
print(xs, len(xs), xs[0], xs[3], xs[-1], xs[-4])
xs[1] = 21
xs[-1] = 41
xs.append(50)
print(xs, xs[1:3], xs[:2], xs[2:], xs[-2:], xs[::2], xs[::-1], xs[10:], xs[-10:2], xs[3:1])
ys = xs + [1, 2]
zs = [0] * 3
print(ys, zs, 21 in xs, 22 in xs, 22 not in xs, xs == [10, 21, 30, 41, 50], xs == ys)
fs = [1.5, 2.5, -3.0]
fs[0] = fs[1] * 2.0
print(fs, fs[-1], fs[1:], fs + [0.5], 2.5 in fs)
ss = ["b", "a"]
ss.append("c")
ss.insert(0, "z")
print(ss, ss.pop(), ss.pop(0), ss, ss.count("a"))
ss.extend(["x", "y"])
ss.reverse()
print(ss, ",".join(ss), len(ss))
bs = [True, False]
bs.append(True)
print(bs, bs[1], bs[-1])
nested = [[1, 2], [3]]
nested[0].append(9)
print(nested, nested[0][2], len(nested[1]), nested[-1][-1])
big = [2**70, 1]
print(big, big[0] + 1)
empty = []
print(empty, len(empty), [[]], [()])
i = 2
print(xs[i], xs[i - 3], xs[i * 2 - 1])
