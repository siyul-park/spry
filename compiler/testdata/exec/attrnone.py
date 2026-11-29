class N:
    def __init__(self, v: int) -> None:
        self.v = v
        self.next: N | None = None


head = N(1)
head.next = N(2)
print(head.v)
print(head.next.v)
m = head.next.next
print(m is None)
print(m.v)
