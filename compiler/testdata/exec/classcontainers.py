class Item:
    def __init__(self, name: str, qty: int) -> None:
        self.name = name
        self.qty = qty
        self.tags: list[str] = []
        self.parent: Item | None = None

    def label(self) -> str:
        return self.name + "x" + str(self.qty)


class Box(Item):
    def label(self) -> str:
        return "[" + self.name + "]"


items = [Item("a", 1), Box("b", 2), Item("c", 3)]
items[0].tags.append("t1")
items[0].tags.append("t2")
items[2].parent = items[1]
print(len(items[0].tags), items[0].tags)
labels = [i.label() for i in items]
print(labels)
by_name = {i.name: i for i in items}
print(by_name["b"].label(), len(by_name))
last = items[2].parent
if last is not None:
    print(last.name, last.label())
print(items[1].parent is None, items[2].parent is items[1])
seen = {items[0]: 1, items[1]: 2}
seen[items[0]] += 5
print(seen[items[0]], seen[items[1]], items[2] in seen)
for it in seen:
    print(it.name)
