print(int("42"), int(3.9), int(-3.9), int(True), int(" 7 "), abs(-5), abs(-(2**64)))
print(repr("it's"), repr('say "hi"'), repr("tab\t"), str(1.0), str(None), str(True), str(2**70), str(-5))
print(len("héllo"), len(""), "ab" + "cd", "a" < "b", "x" == "x", "b" >= "c", "ab" != "ab")
print("a", 1, 2.5, None, True, sep="-", end="!\n")
print()
print("x", end="")
print("y")
n = 3
print(f"n={n}, f={n / 2}, s={'x'}", f"{True} {None}")
