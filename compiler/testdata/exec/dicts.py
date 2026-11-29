def count(ws: list[str]) -> dict[str, int]:
    d: dict[str, int] = {}
    for w in ws:
        if w in d:
            d[w] += 1
        else:
            d[w] = 1
    return d


print(count(["a", "b", "a", "c", "a"]))
d = {"x": 1, "y": 2, "z": 3}
del d["x"]
d["x"] = 10
d["y"] = 20
print(d, list(d), list(d.keys()))
big = {2**70: "a"}
big[2**69 * 2] = "b"
print(big, len(big))
e = {True: "t", False: "f"}
print(e[True], e[False])
f = {1.5: "a", -0.0: "z"}
f[0.0] = "w"
print(len(f), f[0.0], f[-0.0])
n = {1: {"a": [1, 2]}, 2: {"b": [3]}}
n[1]["a"].append(3)
print(n)
print(d.get("x"), d.get("q"), d.get("q", -1))
print(d.setdefault("w", 5), d.setdefault("w", 6), d)
print(d.pop("w"), d.pop("nope", None), d)
u = {"p": 1}
u.update({"q": 2, "p": 3})
print(u, u == {"p": 3, "q": 2}, u == {"p": 3}, u.copy() == u)
u.clear()
print(u, len(u), bool(u))
s = {3, 1, 2}
s.add(2)
s.add(9)
s.discard(1)
s.discard(100)
s.remove(3)
print(s, len(s), 9 in s, 3 in s, 3 not in s)
t = set()
print(t, set([1, 2, 2, 3]), s.union({7}) == {2, 9, 7}, s.intersection({2, 9, 5}) == {2, 9}, s.difference({2}))
for k, v in {"a": 1, "b": 2}.items():
    print(k, v)
for v in {"a": 1, "b": 2}.values():
    print(v)
print({i: i * i for i in range(4)})
print(repr({"k": [1, {2: None}]}), str({1.0: True}))
x: dict[str, float] = {"a": 1.5}
x["b"] = x["a"] * 2
print(x, x["b"] + 1.0, x.get("b", 0.0))
