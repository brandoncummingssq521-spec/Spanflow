"""Local comparison on public fixtures. Reports wall time and UTF-8 bytes."""
import argparse
import hashlib
import json
import statistics
import subprocess
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SOURCE = "internal/python/workflows.py"
BASE = [sys.executable, "-ISB", "-X", "utf8", "-c"]
RANGES = [(5, 34), (66, 95), (125, 154)]


def read_ranges(output, numbered):
    rows = []
    for line in output.splitlines():
        if numbered:
            rows.append(line.split(": ", 1)[1])
        elif not line.startswith(SOURCE + ":"):
            rows.append(line)
    return rows


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--rounds", type=int, default=10)
    args = parser.parse_args()
    if args.rounds < 2:
        parser.error("use at least two rounds")
    exe = str(args.binary.resolve(strict=True))
    text = (ROOT / SOURCE).read_text("utf8").splitlines()
    cases = {
        "lines": (
            BASE + [("from pathlib import Path\n"
                    f"lines=Path({SOURCE!r}).read_text('utf8').splitlines()\n"
                    f"for a,b in {RANGES!r}:\n"
                    " for n in range(a,b+1): print(f'{n}: {lines[n-1]}')")],
            [exe, "lines", *(f"{SOURCE}:{a}-{b}" for a, b in RANGES)],
        ),
        "json": (
            BASE + [("import json;d=json.load(open('examples/data.json',encoding='utf8'));"
                    "print(json.dumps([d['build']['parts'][1]['size']]))")],
            [exe, "json", "examples/data.json", "/build/parts/1/size"],
        ),
        "hash": (
            BASE + [("import os,hashlib,sys;p=sys.argv[1];"
                    "print(os.stat(p).st_size,hashlib.file_digest(open(p,'rb'),'sha256').hexdigest(),p)"),
                    SOURCE],
            [exe, "hash", SOURCE],
        ),
    }
    result = {}
    for name, commands in cases.items():
        times = [[], []]
        for i in range(args.rounds + 1):
            outputs = ["", ""]
            for side in ([1, 0] if i % 2 else [0, 1]):
                start = time.perf_counter_ns()
                run = subprocess.run(commands[side], cwd=ROOT, capture_output=True, timeout=30,
                                     check=True)
                ms = (time.perf_counter_ns() - start) / 1e6
                if i:
                    times[side].append(round(ms, 3))
                outputs[side] = run.stdout.decode("utf8").replace("\r\n", "\n")
            if name == "lines":
                expected = [line for a, b in RANGES for line in text[a-1:b]]
                assert read_ranges(outputs[0], True) == read_ranges(outputs[1], False) == expected
            else:
                assert outputs[0] == outputs[1]
                if name == "hash":
                    assert hashlib.sha256((ROOT / SOURCE).read_bytes()).hexdigest() in outputs[1]
        result[name] = {key: {"ms": t, "median_ms": round(statistics.median(t), 3),
                              "stdout_bytes_lf": len(out.encode("utf8"))}
                        for key, t, out in zip(("python", "spanflow"), times, outputs, strict=True)}
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
