try:
    raise KeyError()
except KeyError as e:
    print(repr(e), str(e) == "", e.args)

raise ValueError
