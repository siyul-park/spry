def scan():
    for k in range(3, -3, -1):
        print(1 << k, 64 >> k)


print("before")
scan()
print("after")
