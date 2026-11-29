def swallow(n):
    try:
        return
    except:
        return
    finally:
        n


def value(n):
    try:
        return n + 1
    finally:
        n


def nested(n):
    try:
        try:
            return
        finally:
            n
    finally:
        n


def handler_only(n):
    try:
        n
    except:
        return
    finally:
        n


swallow(1)
value(1)
nested(1)
handler_only(1)
