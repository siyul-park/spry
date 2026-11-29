def a() -> None:
    try:
        raise KeyError("first")
    except KeyError as e:
        try:
            raise ValueError("second") from e
        except ValueError:
            raise TypeError("third")


a()
