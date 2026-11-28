s = "héllo wörld"
print(len(s), s[0], s[1], s[-1], s[1:4], s[::-1], s[::2], s[20:], s[-3:])
for c in "añ😀":
    print(c)
print(s.upper(), s.lower(), "abc".capitalize(), "a b c".title())
print("a,b,,c".split(","), "  a  b ".split(), "a b c".split(None, 1), "a,b,c".split(",", 1))
print("-".join(["x", "y", "z"]), "".join([]), ",".join(["q"]))
print("  pad ".strip() + "|", "xxaxx".strip("x"), "  a ".lstrip() + "|", "  a ".rstrip() + "|")
print("abcabc".replace("b", "B"), "abcabc".replace("b", "", 1), "ab".startswith("a"), "ab".endswith("c"))
print("héllo".find("l"), "héllo".find("z"), "abab".count("ab"), "a" * 3, "b" in "abc", "bc" in "abc", "d" not in "abc")
print("x".center(5, "*"), "ab".center(5), "ab".ljust(4, "-") + "|", "ab".rjust(4) + "|", "42".zfill(5), "-4".zfill(4))
print("12".isdigit(), "ab".isalpha(), " ".isspace(), "".isdigit())
print("a" < "b", "ab" == "ab", "b" >= "a")
n = 3
print(f"{n:>4}|{n:<4}|{n:^5}|{n:04}|{n:+d}|{n:x}|{n:#b}|{3.14159:.2f}|{2.5:8.1f}|{'s':>3}|{n!r}|{1234567:,}")
print(f"{1e-7:g} {12345.678:e} {0.5:%} {'abc':.2}")
