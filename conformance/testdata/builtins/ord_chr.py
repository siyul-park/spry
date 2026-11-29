word = "héllo, wörld"
print([ord(c) for c in word])
print(ord("a"), ord("é"), ord("€"), ord("\U0001f600"), chr(97), chr(233), chr(0x20AC), chr(0x1F600), chr(0))
print("".join([chr(ord(c) + 1) for c in "HAL"]))
print(sum(ord(c) for c in "abc"), max(ord(c) for c in word), chr(ord("a") + 25))


def bad_ord(s):
    try:
        print(ord(s))
    except TypeError as e:
        print(e)


def bad_chr(n):
    try:
        print(chr(n))
    except ValueError as e:
        print(e)


bad_ord("")
bad_ord("ab")
bad_chr(-1)
bad_chr(0x110000)
bad_chr(10**30)
