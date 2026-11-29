import math

print(math.pow(0.0, -math.inf), math.pow(-0.0, -math.inf), math.pow(2.0, -math.inf), math.pow(0.5, math.inf))
big = 10**400
print(math.log(big), math.log2(big), math.log10(big), math.log(2**1100), math.log(big, 10), math.log(2.0, 10**400))
print(math.log(1), math.log2(1), math.log10(10**5), math.log(10**18), math.log(2**53 + 1))


def attempt(label, message):
    print(label, message)


def sqrt_big():
    try:
        math.sqrt(big)
    except OverflowError as e:
        attempt("sqrt", e)


def log_zero_int():
    try:
        math.log(0)
    except ValueError as e:
        attempt("log0", e)


def log_negative_big():
    try:
        math.log2(-big)
    except ValueError as e:
        attempt("log2neg", e)


def log_float_zero():
    try:
        math.log(0.0)
    except ValueError as e:
        attempt("logf0", e)


def log_base_zero():
    try:
        math.log(8, 0)
    except ValueError as e:
        attempt("base0", e)


def log_base_zero_float():
    try:
        math.log(8, 0.0)
    except ValueError as e:
        attempt("base0f", e)


def log_base_one():
    try:
        math.log(8, 1)
    except ZeroDivisionError as e:
        attempt("base1", e)


sqrt_big()
log_zero_int()
log_negative_big()
log_float_zero()
log_base_zero()
log_base_zero_float()
log_base_one()
