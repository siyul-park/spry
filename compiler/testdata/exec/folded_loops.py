xs = [3, 1, 2, 5, 4]
fs = [0.5, 2.5, 1.5, 0.1, 0.2, 0.3]
ws = ["b", "a", "c"]
print(sum(x * x for x in xs), sum(x for x in range(10) if x % 2), sum(x * 0.1 for x in xs), sum(f for f in fs))
print(sum(0.1 for _ in range(10)), sum(1e100 if i == 0 else (1.0 if i == 1 else -1e100) for i in range(3)))
print(min(x * 3 for x in xs), max(x * 3 for x in xs), min(f for f in fs), max(f * 2 for f in fs), min(w for w in ws), max(w + "!" for w in ws))
print(any(x > 4 for x in xs), any(x > 9 for x in xs), all(x > 0 for x in xs), all(x > 1 for x in xs))
print(any(x for x in []), all(x for x in []))
print(sum(a * b for a in range(3) for b in range(4) if a != b))
calls = []
def probe(x):
    calls.append(x)
    return x > 1
print(any(probe(x) for x in xs), calls)
calls2 = []
def probe2(x):
    calls2.append(x)
    return x > 1
print(all(probe2(x) for x in xs), calls2)
def e1():
    try:
        min(x for x in xs if x > 100)
    except ValueError as e:
        print(e)
    try:
        max(x for x in xs if x > 100)
    except ValueError as e:
        print(e)
e1()
print(sum(x for x in []))
print(min(float("nan") if i == 0 else 1.0 for i in range(2)), min(1.0 if i == 0 else float("nan") for i in range(2)))
print(max(float("nan") if i == 0 else 1.0 for i in range(2)), max(1.0 if i == 0 else float("nan") for i in range(2)))
print(sum(True for _ in range(3)), sum(x > 2 for x in xs))
