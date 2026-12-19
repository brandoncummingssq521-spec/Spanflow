# Spanflow

[Download v0.1.0 for Windows x64](https://github.com/brandoncummingssq521-spec/Spanflow/releases/download/v0.1.0/spanflow-0.1.0-windows-amd64.zip) · [简体中文](README.zh-CN.md) · [Commands](docs/commands.md) · [Benchmarks](docs/benchmarks.md)

**Get the context you need from a local project in one command.** Spanflow groups matching lines, extracts Python definitions without importing the file, and summarizes diagnostics while keeping the raw report. Use it in a terminal, in CI, or with a coding agent such as Codex.

No service, account, network API, telemetry, or persistent result cache. The Go build uses only the standard library.

## Try it

The Windows x64 portable archive contains `bin/spanflow.exe`. Extract the archive first. From its root, run these commands in PowerShell.

~~~powershell
.\bin\spanflow.exe version
.\bin\spanflow.exe doctor
.\bin\spanflow.exe json examples/data.json /build/name /build/parts/1/size
.\bin\spanflow.exe lines examples/app.py:4-5 examples/app.py:9-11
~~~

The JSON example prints `["demo",128]`. The second example returns two source ranges with one header per range. Neither command requires Python.

### Build from source

This release targets Windows x64. Use Go 1.22 or later. Run from the directory containing go.mod.

~~~powershell
go test ./...
go build -trimpath -o bin/spanflow.exe .
.\bin\spanflow.exe find normalize examples/app.py
~~~

Use the binary by its absolute path from another project, or put its folder on your PATH yourself. No installation script changes your shell or Codex configuration.

## Nine commands

Examples below use `spanflow` as shorthand for the executable. Quote paths with spaces, including the range suffix.

| Example | What comes back | Additional dependency |
| --- | --- | --- |
| `spanflow start examples --brief` | Known entry points, up to 30 status and brief lines, bounded Git status | Python 3.11+, Git for a repo |
| `spanflow code examples/app.py Reader.fetch normalize` | Exact Python spans with decorators, in source order | Python 3.11+ |
| `spanflow find normalize examples/app.py` | Literal matches with two lines of context | None |
| `spanflow lines examples/app.py:4-5 examples/app.py:9-11` | Inclusive ranges, one-based, consecutive same-file reads shared | None |
| `spanflow json examples/data.json /build/parts/1/size` | Selected values as a JSON array | None |
| `spanflow hash examples/app.py examples/data.json` | Bytes, SHA-256 and path | None |
| `spanflow check --isolated examples/app.py` | Ruff counts, locations, fixes and a raw report path on issues | Ruff |
| `spanflow media clip.mp4 voice.wav` | Stream metadata for your own local files, in input order | ffprobe with the fd protocol |
| `spanflow vault-check examples/notes` | Broken or ambiguous wiki links in a chosen folder | Python 3.11+ |

Python helpers ship inside the executable. Choose a specific interpreter with an absolute `SPANFLOW_PYTHON` path. The Python commands use isolated mode without site packages. `doctor` lists discovered paths. Use the smoke suite to verify actual capabilities.

## Use with Codex

Try the examples first. If useful, adapt [this short optional instruction](examples/AGENTS.example.md) in a project you control. Replace the command name with an absolute executable path when needed. No MCP server is required. Keep existing permission boundaries and project-specific tests.

## Boundaries

Only pass authorized non-sensitive files and trusted projects. Filename checks cannot detect secrets inside arbitrary content. Outputs can include source, absolute paths and diagnostics. Avoid private configs and credentials. The tool does not provide a sandbox.

Most operations are read-only. Ruff reports may be written to the system temp directory. The note checker is read-only by default. Index generation requires `--write-index`. An explicitly requested external script adapter executes local Python with your permissions. Read [the contract](docs/commands.md) before using it.

## Verify or contribute

~~~powershell
go vet ./...
go test -count=1 ./...
python tests/smoke.py bin/spanflow.exe
python tools/benchmark.py bin/spanflow.exe --rounds 10
~~~

Use Python 3.11+. Add `--full` to the smoke command to require Ruff and ffprobe. [Contributing](CONTRIBUTING.md) covers test scope, packaging and privacy. Source is offered under the [MIT license](LICENSE).
