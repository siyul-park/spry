import math

print(math.pi, math.e, math.inf, math.nan, math.tau)
print(math.floor(2.5), math.ceil(2.5), math.floor(-2.5), math.ceil(-2.5), math.floor(3.0), math.ceil(-0.5))
print(math.floor(1e30), math.ceil(-1e30), math.floor(4611686018427387904.0), math.ceil(-4611686018427387905.0))
print(math.sqrt(16.0), math.sqrt(2), math.sqrt(0.0), math.sqrt(math.inf), math.sqrt(9), math.fabs(-3.5), math.fabs(2))
print(math.sin(1.0), math.cos(1.0), math.tan(1.0), math.atan(1.0), math.atan2(1.0, -1.0), math.exp(1.0))
print(math.log(10.0), math.log(8.0, 2.0), math.log2(8.0), math.log10(1000.0), math.pow(2.0, 10.0), math.isqrt(99), math.isqrt(10**30))
print(math.isnan(math.nan), math.isnan(1.0), math.isinf(-math.inf), math.isinf(1.0))


def norm(x, y):
    return math.sqrt(x * x + y * y)


total = 0.0
for i in range(1, 6):
    total = total + norm(float(i), 1.0)
print(total)


def attempt(name, value):
    print(name, value)


def sqrt_neg():
    try:
        math.sqrt(-1.0)
    except ValueError as e:
        attempt("sqrt", e)


def floor_inf():
    try:
        math.floor(math.inf)
    except OverflowError as e:
        attempt("floor inf", e)


def ceil_nan():
    try:
        math.ceil(math.nan)
    except ValueError as e:
        attempt("ceil nan", e)


def log_zero():
    try:
        math.log(0.0)
    except ValueError as e:
        attempt("log", e)


def log_base_one():
    try:
        math.log(8.0, 1.0)
    except ZeroDivisionError as e:
        attempt("log base", e)


def exp_big():
    try:
        math.exp(1000.0)
    except OverflowError as e:
        attempt("exp", e)


def sin_inf():
    try:
        math.sin(math.inf)
    except ValueError as e:
        attempt("sin", e)


def pow_domain():
    try:
        math.pow(-8.0, 0.5)
    except ValueError as e:
        attempt("pow", e)


def isqrt_neg():
    try:
        math.isqrt(-4)
    except ValueError as e:
        attempt("isqrt", e)


sqrt_neg()
floor_inf()
ceil_nan()
log_zero()
log_base_one()
exp_big()
sin_inf()
pow_domain()
isqrt_neg()
