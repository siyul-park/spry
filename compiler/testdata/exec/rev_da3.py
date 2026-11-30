class A:
    def m(self, k):
        return k + 1
class B(A):
    def m(self, k):
        return k * 10
def callm(o, v):
    return o.m(v)
print(callm(A(), 1), callm(B(), 1))
