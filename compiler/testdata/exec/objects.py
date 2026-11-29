class Plain:
    pass


class Counter:
    def __init__(self) -> None:
        self.count = 0
        self.ratio = 0.5
        self.label = "c"
        self.flag = False

    def tick(self) -> int:
        self.count += 1
        return self.count


p = Plain()
q = p
print(p is q, p is Plain(), p == q)
c = Counter()
c.tick()
c.tick()
print(c.count, c.ratio, c.label, c.flag)
c.flag = True
c.ratio = c.ratio * 4
print(c.flag, c.ratio)
d = {c: 1}
d[c] = d[c] + 1
print(d[c], len(d), c in d)
s = {c, p}
print(len(s))
