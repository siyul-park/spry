import sys
xs = [1, 2, 3]
fs = [1.5, 2.5]
ss = ["a", "b"]
sep = "-"
end = "!\n"
print(*xs)
print(*xs, sep=", ")
print(*fs, *ss, sep=sep, end=end)
print(1, 2.5, "x", sep=sep)
print(1, "y", end=end)
print("a", "b", sep=sep, end=end, flush=True)
print(*ss, flush=False)
print()
print("only", end="")
print()
t = (1, "two", 3.0)
print(*t)
print(*t, sep="|")
f = True
print("flush", flush=f)
def opt(b):
    if b:
        return "+"
    return "\n"


print("opt", "x", sep=opt(True), end=opt(False))
print("opt", "x", sep=opt(False), end=opt(True))
print()
