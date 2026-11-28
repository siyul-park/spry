counter = 0


def bump(by):
    global counter
    counter += by
    return counter


bump(2)
print(counter)
