class Version:
    def __init__(self, major: int, minor: int):
        self.major = major
        self.minor = minor

    def __lt__(self, other: "Version") -> bool:
        if self.major != other.major:
            return self.major < other.major
        return self.minor < other.minor


def versions() -> list[Version]:
    return [Version(2, 1), Version(1, 9), Version(2, 0), Version(1, 9), Version(0, 5)]


def show(vs: list[Version]) -> str:
    out = []
    for v in vs:
        out.append(str(v.major) + "." + str(v.minor))
    return " ".join(out)


floats = [3.5, -0.0, 0.0, -2.25, 1e300, 3.5, -1e300, 0.5]
ints = [5, -3, 10**30, 7, -(10**30), 0, 7, 2**62, -(2**62)]
words = ["pear", "apple", "fig", "apple", "Zebra", "é", "", "fig2"]

print(sorted(floats))
print(sorted(floats, reverse=True))
print(sorted(ints))
print(sorted(ints, reverse=True))
print(sorted(words))
print(sorted(words, reverse=True))
print(sorted([]) == [], sorted([1]), sorted(["a"]))
print(show(sorted(versions())), show(sorted(versions(), reverse=True)))
print(sorted(x * 2 for x in ints))
print(floats, ints)
print(sorted(ints, key=lambda n: -n), sorted(words, key=lambda w: len(w)))
