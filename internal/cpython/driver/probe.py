"""Probe driver: runs a program twice, plain and instrumented, and reports
failed type probes.

usage: probe.py   (JSON request on stdin)

The request is {"filename", "dir", "original", "source", "specs", "timeout"}.
source is original with `__spry_probe__((expr), id)` wrapped around
expressions; specs maps each id to a list of alternatives, {"b": name} for a
builtin class and {"c": name} for a class of the program's own module. The
specs are strict: int excludes bool, and float excludes bool but accepts int
(annotation promotion, see accepts).

Each run gets a fresh __main__ with an empty stdin and discarded stdout and
stderr; whatever the program raises, SystemExit included, ends it quietly.
The probe frames can deepen the stack by a few, so the instrumented run has a
slightly higher recursion limit.

The reply is one JSON object: "original" and "instrumented" are the outcomes
("" for a normal end, "SystemExit:<code>" or the exception class name),
"timeout" says a run overran its time (the program may have swallowed the
first alarm), "probes" and "unresolved" count the probes reached and those
whose class name was not a class, and "failures" holds one {"id", "expected",
"actual"} per failing id (first value seen).
"""

import builtins
import json
import os
import signal
import sys
import types

RECURSION_SLACK = 16


class ProbeTimeout(BaseException):
    pass


def outcome(exc):
    if isinstance(exc, SystemExit):
        return "SystemExit:%s" % (exc.code,)
    return type(exc).__name__


def main():
    req = json.load(sys.stdin)
    specs = {int(k): v for k, v in req["specs"].items()}
    real_out = sys.stdout
    sink = open(os.devnull, "w")
    sys.stdin = open(os.devnull)
    base = {name for name in sys.modules}

    mod = None
    resolved = {}
    failures = {}
    state = {"probes": 0, "unresolved": 0, "timeout": False}
    outcomes = {"original": "", "instrumented": ""}

    def resolve(i):
        classes = []
        for alt in specs[i]:
            if "b" in alt:
                cls = getattr(builtins, alt["b"], None)
                if alt["b"] == "NoneType":
                    cls = type(None)
            else:
                cls = mod.__dict__.get(alt["c"])
            if not isinstance(cls, type):
                return False
            classes.append(cls)
        return classes

    def accepts(value, classes):
        for cls in classes:
            if cls is int:
                if isinstance(value, int) and not isinstance(value, bool):
                    return True
            elif cls is float:
                # Lenient on purpose: a float annotation promotes an int
                # (`x: float = 1`, a float parameter passed an int), and
                # spry keeps the value as 1.0 where CPython keeps the int 1.
                # That divergence is known; bool stays excluded.
                if isinstance(value, (float, int)) and not isinstance(value, bool):
                    return True
            elif isinstance(value, cls):
                return True
        return False

    def probe(value, i):
        state["probes"] += 1
        want = resolved.get(i)
        if want is None:
            want = resolved[i] = resolve(i)
        if want is False:
            state["unresolved"] += 1
            return value
        if not accepts(value, want) and i not in failures:
            failures[i] = {
                "id": i,
                "expected": specs[i],
                "actual": type(value).__qualname__,
            }
        return value

    builtins.__spry_probe__ = probe

    def report():
        out = dict(outcomes)
        out.update(
            probes=state["probes"],
            unresolved=state["unresolved"],
            timeout=state["timeout"],
            failures=sorted(failures.values(), key=lambda f: f["id"]),
        )
        real_out.write(json.dumps(out))
        real_out.flush()

    fired = []

    def alarm(signum, frame):
        state["timeout"] = True
        fired.append(1)
        if len(fired) > 1:
            report()
            os._exit(0)
        signal.setitimer(signal.ITIMER_REAL, 2)
        raise ProbeTimeout()

    def run(source):
        nonlocal mod
        mod = types.ModuleType("__main__")
        mod.__file__ = req["filename"]
        mod.__builtins__ = builtins
        resolved.clear()
        for name in list(sys.modules):
            if name not in base:
                del sys.modules[name]
        sys.modules["__main__"] = mod
        fired.clear()
        signal.setitimer(signal.ITIMER_REAL, req["timeout"])
        try:
            exec(compile(source, req["filename"], "exec"), mod.__dict__)
            result = ""
        except BaseException as exc:  # SystemExit and timeouts included
            result = outcome(exc)
        signal.setitimer(signal.ITIMER_REAL, 0)
        return result

    sys.path.insert(0, req["dir"])
    sys.argv = [req["filename"]]
    sys.stdout = sys.stderr = sink
    signal.signal(signal.SIGALRM, alarm)
    outcomes["original"] = run(req["original"])
    limit = sys.getrecursionlimit()
    sys.setrecursionlimit(limit + RECURSION_SLACK)
    outcomes["instrumented"] = run(req["source"])
    sys.setrecursionlimit(limit)
    sys.stdout = sys.stderr = sink
    report()


main()
