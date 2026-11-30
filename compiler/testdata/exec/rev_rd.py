print(round(2.5), round(3.5), round(-0.5), round(2.675, 2), round(1234.5, -2), round(0.5, 0), round(1e300, -301))
print(divmod(7, -2), divmod(-7.5, 2.0), divmod(2**70, 3))
try:
    divmod(1, 0)
except ZeroDivisionError as e:
    print(e)
try:
    divmod(1.0, 0.0)
except ZeroDivisionError as e:
    print(e)
print(round(5, 1) if False else 0)
x = round(7)
print(x)
