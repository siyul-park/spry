def head(t):
    match t:
        case (0, 0, *rest):
            return rest
        case _:
            return None


head(())
