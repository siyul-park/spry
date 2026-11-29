d = {"a": 1, "b": 2, "c": 3}
del d["a"]
d["a"] = 4
d["b"] = 5
print(d)
print(list(d), len(d))
e: dict[int, str] = {}
for i in range(5):
    e[i * 7 % 5] = str(i)
print(e)
e.pop(3)
e[3] = "again"
print(e, 3 in e, 9 in e)
