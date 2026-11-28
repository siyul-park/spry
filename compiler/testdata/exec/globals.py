counter = 0
label = "n"


def bump(by):
    global counter
    counter += by
    return counter


def show():
    return label + str(counter)


bump(2)
bump(40)
print(show(), counter)
total = 0
for_each = 0
while for_each < 5:
    total += for_each
    for_each += 1
print(total)
