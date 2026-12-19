# Measuring Spanflow

From a source checkout with a built executable, run the following in PowerShell.

~~~powershell
python tools/benchmark.py bin/spanflow.exe --rounds 10
~~~

On Unix use the name of your local binary. The benchmark needs Python 3.11+ and standard libraries only. It reads the public fixtures and source files in this repository. It does not need a model, a private notebook, or an API key.

Each case warms up both paths once and alternates execution order. The harness times the child process through complete stdout capture. It checks the same 90 source lines against a Python reader with per-line numbering, then compares JSON values and a file hash against concise Python calls. The report includes every measured duration, medians, and stdout byte counts after normalizing line endings to LF.

## A sample run

Windows x64, Python 3.12, Go 1.27.3, 10 measured pairs. See [raw measurements](sample.json).

| Case | Python median ms | Spanflow median ms | Python → Spanflow stdout bytes |
| --- | ---: | ---: | ---: |
| Three ranges | 145.076 | 44.805 | 3,874 → 3,607 |
| One JSON value | 112.465 | 37.781 | 6 → 6 |
| One SHA-256 | 90.755 | 40.477 | 100 → 100 |

These are process timings for small files. Interpreter startup, disk speed, the caller and OS load affect the result. The sample does not measure model tokens, network latency, native competitors or a complete agent session. Earlier private workflows used different commands and data. Their numbers are not a performance guarantee for this release.

For an agent-specific comparison, use the same inputs, preserve failures, record all calls including setup and retrieval, and charge any added project instructions once per context. Do not publish logs containing code or local identities.
