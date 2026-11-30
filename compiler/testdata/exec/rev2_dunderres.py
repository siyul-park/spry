from typing import Any
class N:
    def __bool__(self):
        return 0
class S:
    def __str__(self):
        return 5
class R:
    def __repr__(self):
        return 5
class L:
    def __len__(self):
        return -1
def b(x: Any):
    try:
        print(bool(x))
    except TypeError as e:
        print("TE", e)
    except ValueError as e:
        print("VE", e)
def s(x: Any):
    try:
        print(str(x))
    except TypeError as e:
        print("TE", e)
def r(x: Any):
    try:
        print(repr(x))
    except TypeError as e:
        print("TE", e)
def n(x: Any):
    try:
        print(not x)
    except TypeError as e:
        print("TE", e)
b(N()); b(L()); s(S()); r(R()); n(N()); s(R())
