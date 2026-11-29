class Point:
    dims = 2

    def __init__(self, x: int, y: int) -> None:
        self.x = x
        self.y = y
        self.label = "p"
        self.weight = 1.5

    def shift(self, dx: int, dy: int) -> "Point":
        return Point(self.x + dx, self.y + dy)

    def norm1(self) -> int:
        return abs(self.x) + abs(self.y)


class Node:
    def __init__(self, v: int) -> None:
        self.v = v
        self.next: Node | None = None


p = Point(1, -2)
q = p.shift(3, 4)
q.label = "q"
q.weight = q.weight * 2
print(p.x, p.y, q.x, q.y, q.label, q.weight, p.norm1(), Point.dims)
alias = p
alias.x = 10
print(p.x, p is alias, p is q)

head = Node(1)
head.next = Node(2)
head.next.next = Node(3)
total = 0
cur: Node | None = head
while cur is not None:
    total += cur.v
    cur = cur.next
print(total)
