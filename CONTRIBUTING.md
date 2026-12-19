# Contributing

Build with Go 1.22+ and use Python 3.11+ for integration checks. Keep the default build free of nonstandard Go dependencies. New features should have small fixtures, failure tests and documented output limits. Keep raw inputs private.

1. Format changed Go files with gofmt.
2. Run `go vet ./...` and `go test -count=1 ./...`.
3. Build the CLI and run `python tests/smoke.py PATH_TO_BINARY --full` with Git, Ruff and an fd-capable ffprobe available. Without --full, missing optional integrations are skipped.
4. Include both the before and after commands for performance changes. Verify equal results and record slow samples.
5. Review the files to be published. Never include user configs, raw reports, credentials or private fixtures.

## Making a local release

Use a clean checkout with all release files tracked by Git. Build a local binary using `go build -buildvcs=false -trimpath -ldflags="-s -w" -o bin/spanflow.exe .` on Windows. Run the checks above. Then run `python tools/package.py bin/spanflow.exe windows-amd64` to create source and portable archives plus SHA256SUMS in a fresh dist directory. Use the matching Go installation to supply the Go notices. The packager works offline, refuses an occupied destination and never publishes.

## Reporting problems

Share a minimal public fixture, the Spanflow version, OS, dependency versions and redacted output. For sensitive issues, contact the maintainer privately before posting reproductions. Do not upload real secrets or notebooks.
