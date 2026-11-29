def f():
    def g():
        return h()

    r = g()

    def h():
        return 1

    return r


f()
