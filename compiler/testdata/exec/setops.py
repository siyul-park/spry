s = {1, 2, 3}
t = {3, 4}
s.add(4)
s.discard(1)
print(len(s), 4 in s, 1 in s, 1 not in s)
print(s.union(t) == {2, 3, 4}, s.intersection(t) == {3, 4}, s.difference(t) == {2}, s == {2, 3, 4})
u = set()
for x in [5, 5, 6]:
    u.add(x)
print(u, len(set([7, 7, 8])), len(set()))
u.update({9})
print(u.copy() == u, len(u))
print(u.pop() in {5, 6, 9}, len(u))
w = {"b", "a"}
print(len(w), "a" in w, {1.5}, {True})
for name in w:
    print(len(name))
