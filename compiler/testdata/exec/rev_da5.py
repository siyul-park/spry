from typing import Any
class A:
    def m(self):
        return 1
class B:
    def m(self):
        return 2
def callm(o: Any):
    return o.m()
print(callm(A()), callm(B()))
