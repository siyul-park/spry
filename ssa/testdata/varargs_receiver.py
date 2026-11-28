class Base:
    def show(*args):
        return len(args)


class Plain(Base):
    def show(self):
        return 2


Base().show()
Plain().show()
