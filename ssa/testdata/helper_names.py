s = {x for x in range(3)}
s.add(5)
print(len(s))

xs = [x for x in range(3)]
xs.append(5)

d = {x: x for x in range(3)}
d.update({7: 8})
