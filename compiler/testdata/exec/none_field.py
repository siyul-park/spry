class Node:
    def __init__(self, left, right):
        self.left = left
        self.right = right


class Holder:
    def __init__(self):
        self.item = None
        self.name = "h"


def make(d):
    if d == 0:
        return Node(None, None)
    return Node(make(d - 1), make(d - 1))


def check(n):
    if n.left is None:
        return 1
    return 1 + check(n.left) + check(n.right)


h = Holder()
print(h.item is None, h.name)
h.item = Node(None, None)
print(h.item is None, check(h.item))
h.item = None
print(h.item is None)
print(check(make(10)))
x = None
print(x is None, x is not None, x)
