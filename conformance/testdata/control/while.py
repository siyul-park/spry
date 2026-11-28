n = 5
fact = 1
while n > 1:
    fact *= n
    n -= 1
print(fact)

i = 0
total = 0
while i < 10:
    i += 1
    if i % 2 == 0:
        continue
    if i > 7:
        break
    total += i
print(i, total)
if total > 10:
    print("big")
elif total > 5:
    print("mid")
else:
    print("small")
